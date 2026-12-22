import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

// what android/embed.py laid out: lib/ (Pung and every instrument's code) and assets/shipped.zip
val embedded = rootProject.file("../build/android/embed")

// Google Play's upload key: the owner's, in no repository (docs/PUNG-ANDROID.md, "Google Play"). Without it a release is not signed.
val uploadKey = File(System.getenv("PUNG_UPLOAD_KEY") ?: (System.getProperty("user.home") + "/.config/pung/android"))

android {
    namespace = "live.pung.android"
    compileSdk = 36
    defaultConfig {
        applicationId = "live.pung.android"
        minSdk = 30
        targetSdk = 36
        versionCode = rootProject.file("BUILD_NUMBER").readText().trim().toInt()   // (raised for every upload)
        versionName = rootProject.file("../VERSION").readText().trim()
        ndk { abiFilters += "arm64-v8a" }
    }
    sourceSets["main"].jniLibs.srcDir(embedded.resolve("jni"))
    sourceSets["main"].assets.srcDir(embedded.resolve("assets"))
    // the instruments' code lies in the app's library folder as files: a program can only be started from there
    packaging { jniLibs { useLegacyPackaging = true; keepDebugSymbols += "**/*.so" } }
    androidResources { noCompress += "zip" }
    buildFeatures { compose = true }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
    signingConfigs { if (uploadKey.resolve("upload.jks").exists()) create("upload") {
        storeFile = uploadKey.resolve("upload.jks"); storePassword = uploadKey.resolve("upload.pass").readText(); keyAlias = "pung-upload"; keyPassword = storePassword
    } }
    buildTypes { release { signingConfig = signingConfigs.findByName("upload"); isMinifyEnabled = true; isShrinkResources = true; proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro") } }
    testOptions { unitTests { isIncludeAndroidResources = true; all { t ->
        t.maxHeapSize = "1536m"
        t.systemProperty("maven.repo.local", rootProject.file("../build/android/m2").path)   // (Robolectric's Android goes with the build, not into the home folder)
        t.systemProperty("pung.shots", rootProject.file("../build/android/shots").path)
        System.getenv("PUNG_DOOR")?.let { d -> t.systemProperty("pung.door", d) }
        t.outputs.upToDateWhen { false }
    } } }
}
kotlin { compilerOptions { jvmTarget.set(JvmTarget.JVM_17); freeCompilerArgs.add("-opt-in=androidx.compose.foundation.layout.ExperimentalLayoutApi") } }

dependencies {
    implementation(platform("androidx.compose:compose-bom:2025.10.00"))
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.activity:activity-compose:1.11.0")
    implementation("androidx.webkit:webkit:1.14.0")
    implementation("androidx.browser:browser:1.9.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.robolectric:robolectric:4.16")
    testImplementation("androidx.compose.ui:ui-test-junit4")
    debugImplementation("androidx.compose.ui:ui-test-manifest")
}
