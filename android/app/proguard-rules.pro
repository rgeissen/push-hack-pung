# called from C (android/jni/pungjni.c) and from the page (WebBridge.kt)
-keep class live.pung.android.Pung { *; }
-keepclassmembers class * { @android.webkit.JavascriptInterface <methods>; }
