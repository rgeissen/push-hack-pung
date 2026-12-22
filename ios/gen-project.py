#!/usr/bin/env python3
"""ios/gen-project.py: writes ios/Pung.xcodeproj (docs/PUNG-IOS.md) from this file, so the project is code that can be
read and reviewed rather than a file Xcode edits: two targets, the app (live.pung.ios) and the Pung Rack's AUv3
extension embedded in it (live.pung.ios.rack), both in the App Group group.live.pung, signed automatically for team
LA65YP49P3, iPad first (TARGETED_DEVICE_FAMILY 2), iOS 17.4 (the device layer's os_sync calls).

    python3 ios/gen-project.py && xcodebuild -project ios/Pung.xcodeproj -scheme Pung -destination 'generic/platform=iOS' \
        -allowProvisioningUpdates build
"""
import hashlib, os

HERE = os.path.dirname(os.path.abspath(__file__))
TEAM, MIN_IOS, VERSION = "LA65YP49P3", "17.4", open(os.path.join(HERE, "..", "VERSION")).read().strip()
# the build's number for App Store Connect: one more for every upload (TestFlight refuses a number it has seen)
BUILD = open(os.path.join(HERE, "BUILD_NUMBER")).read().strip()


def oid(*parts):
    """a stable 24-hex object id from a name: the same project every time it is written"""
    return hashlib.sha1("/".join(parts).encode()).hexdigest()[:24].upper()


def plist(v, ind=0):
    t = "\t" * ind
    if isinstance(v, dict):
        key = lambda k: k if str(k).replace("_", "").replace(".", "").isalnum() else '"' + str(k) + '"'
        return "{\n" + "".join(f"{t}\t{key(k)} = {plist(x, ind + 1)};\n" for k, x in v.items()) + t + "}"
    if isinstance(v, list):
        return "(\n" + "".join(f"{t}\t{plist(x, ind + 1)},\n" for x in v) + t + ")"
    s = str(v)
    if len(s) > 1 and s[0] == s[-1] == '"':
        return s  # (already quoted)
    return s if s.replace("_", "").replace(".", "").isalnum() and s and not s[0].isdigit() or s.isdigit() else '"' + s.replace('"', '\\"') + '"'


TARGETS = [
    {"name": "Pung", "dir": "app", "type": "com.apple.product-type.application", "product": "Pung.app", "ptype": "wrapper.application",
     "bundle": "live.pung.ios", "sources": ["PungApp.swift", "LaunchRide.swift", "SectionRail.swift", "LiveView.swift", "../shared/Rack/RackLive.swift", "PageHost.swift", "Sync.swift", "../shared/PungEngine.swift", "../shared/PungScheme.swift", "../shared/Rack/RackStore.swift", "../shared/Rack/RackLook.swift", "../shared/Rack/PanelView.swift", "../shared/Rack/RackScreen.swift", "../shared/Rack/RackOverview.swift", "../shared/Rack/RackKeys.swift", "../shared/Rack/SyncMark.swift", "../shared/Rack/Appearance.swift", "../shared/Rack/RackPlayKeys.swift", "../shared/Rack/PungBrand.swift", "../shared/Rack/Credits.swift"], "entitlements": "app/app.entitlements",
     "settings": {"GENERATE_INFOPLIST_FILE": "YES", "INFOPLIST_KEY_UILaunchScreen_Generation": "NO",
                  "INFOPLIST_KEY_CFBundleDisplayName": "Pung", "INFOPLIST_KEY_UISupportedInterfaceOrientations_iPad":
                  "UIInterfaceOrientationPortrait UIInterfaceOrientationPortraitUpsideDown UIInterfaceOrientationLandscapeLeft UIInterfaceOrientationLandscapeRight",
                  "INFOPLIST_FILE": "app/Info.plist", "ASSETCATALOG_COMPILER_APPICON_NAME": "AppIcon",
                  "INFOPLIST_KEY_ITSAppUsesNonExemptEncryption": "NO",
                  # Pung, linked into the app too: the Rack plays without a host here (ios/app/PungApp.swift)
                  "SWIFT_OBJC_BRIDGING_HEADER": "shared/Pung-Bridging.h",
                  "LIBRARY_SEARCH_PATHS[sdk=iphonesimulator*]": "$(PROJECT_DIR)/../build/ios/sim",
                  "LIBRARY_SEARCH_PATHS[sdk=iphoneos*]": "$(PROJECT_DIR)/../build/ios/device",
                  "OTHER_LDFLAGS": "-lpung -lresolv -framework Security -framework SystemConfiguration -framework CoreFoundation -Wl,-needed_framework,PungPaths",
                  # the paths library (ios/paths/build.sh), loaded at the app's start; embedded by embed-instruments.sh
                  "FRAMEWORK_SEARCH_PATHS[sdk=iphonesimulator*]": "$(PROJECT_DIR)/../build/ios/sim",
                  "FRAMEWORK_SEARCH_PATHS[sdk=iphoneos*]": "$(PROJECT_DIR)/../build/ios/device",
                  "LD_RUNPATH_SEARCH_PATHS": "$(inherited) @executable_path/Frameworks",
                  "INFOPLIST_KEY_NSBluetoothAlwaysUsageDescription": "Pung plays from a Bluetooth MIDI keyboard you pair with your iPad."},
     "resources": ["Assets.xcassets"],
     # the instruments and the chain host into the app, as frameworks (ios/embed-instruments.sh): an extension may carry
     # no Frameworks of its own (the Rack's reads them from its containing app)
     "script": "\"$PROJECT_DIR/embed-instruments.sh\""},
    {"name": "PungRack", "dir": "rack-au", "type": "com.apple.product-type.app-extension", "product": "PungRack.appex",
     "ptype": "wrapper.app-extension", "bundle": "live.pung.ios.rack", "sources": ["PungRackAudioUnit.swift", "RackRender.m", "RackParams.swift", "../shared/Rack/RackLive.swift", "../shared/PungEngine.swift", "../shared/PungScheme.swift", "../shared/Rack/RackStore.swift", "../shared/Rack/RackLook.swift", "../shared/Rack/PanelView.swift", "../shared/Rack/RackScreen.swift", "../shared/Rack/RackOverview.swift", "../shared/Rack/RackKeys.swift", "../shared/Rack/SyncMark.swift", "../shared/Rack/Appearance.swift", "../shared/Rack/RackPlayKeys.swift", "../shared/Rack/PungBrand.swift", "../shared/Rack/Credits.swift"],
     "entitlements": "rack-au/rack-au.entitlements",
     "settings": {"INFOPLIST_FILE": "rack-au/Info.plist", "GENERATE_INFOPLIST_FILE": "NO", "SKIP_INSTALL": "YES",
                  "LD_RUNPATH_SEARCH_PATHS": "$(inherited) @executable_path/Frameworks @executable_path/../../Frameworks",
                  # Pung, linked as a library (ios/build-engine.sh), for the simulator or the iPad
                  "SWIFT_OBJC_BRIDGING_HEADER": "shared/Pung-Bridging.h",
                  "LIBRARY_SEARCH_PATHS[sdk=iphonesimulator*]": "$(PROJECT_DIR)/../build/ios/sim",
                  "LIBRARY_SEARCH_PATHS[sdk=iphoneos*]": "$(PROJECT_DIR)/../build/ios/device",
                  "OTHER_LDFLAGS": "-lpung -lresolv -framework Security -framework SystemConfiguration -framework CoreFoundation -Wl,-needed_framework,PungPaths",
                  # the paths library, from the containing app's Frameworks (rpath above)
                  "FRAMEWORK_SEARCH_PATHS[sdk=iphonesimulator*]": "$(PROJECT_DIR)/../build/ios/sim",
                  "FRAMEWORK_SEARCH_PATHS[sdk=iphoneos*]": "$(PROJECT_DIR)/../build/ios/device"},
     },
    # a host of our own for the simulator (ios/hosttest-app): never in the app, built only for the simulator
    {"name": "HostTest", "dir": "hosttest-app", "type": "com.apple.product-type.application", "product": "HostTest.app",
     "ptype": "wrapper.application", "bundle": "live.pung.ios.hosttest", "sources": ["HostTestApp.swift"], "entitlements": "",
     # (it plays in the background as a music app does, so a Pung Rack it holds stays live: ios/rack-uitests, Live)
     "settings": {"GENERATE_INFOPLIST_FILE": "YES", "INFOPLIST_FILE": "hosttest-app/Info.plist",
                  "INFOPLIST_KEY_UILaunchScreen_Generation": "YES", "CODE_SIGN_ENTITLEMENTS": ""}},
    # the Rack's face driven as a player drives it, in the simulator (ios/rack-uitests): never in the app
    {"name": "RackUITests", "dir": "rack-uitests", "type": "com.apple.product-type.bundle.ui-testing", "product": "RackUITests.xctest",
     "ptype": "wrapper.cfbundle", "bundle": "live.pung.ios.uitests", "sources": ["RackUITests.swift"], "entitlements": "",
     "settings": {"GENERATE_INFOPLIST_FILE": "YES", "CODE_SIGN_ENTITLEMENTS": "", "TEST_TARGET_NAME": "Pung"}},
]


def main():
    objs = {}
    root = oid("root")
    main_group, products_group = oid("group", "main"), oid("group", "products")
    groups = []
    for t in TARGETS:
        n = t["name"]
        t["id"], t["prod"], t["cfg"] = oid("target", n), oid("product", n), oid("cfglist", n)
        t["src_phase"], t["fw_phase"], t["res_phase"] = oid("sources", n), oid("frameworks", n), oid("resources", n)
        t["group"] = oid("group", n)
        objs[t["prod"]] = {"isa": "PBXFileReference", "explicitFileType": t["ptype"], "includeInIndex": 0,
                           "path": t["product"], "sourceTree": "BUILT_PRODUCTS_DIR"}
        children, files, res = [], [], []
        for r in t.get("resources", []):
            f, b = oid("file", n, r), oid("build", n, r)
            objs[f] = {"isa": "PBXFileReference", "lastKnownFileType": "folder.assetcatalog", "path": r, "sourceTree": '"<group>"'}
            objs[b] = {"isa": "PBXBuildFile", "fileRef": f}
            children.append(f); res.append(b)
        for s in t["sources"] + ([os.path.basename(t["entitlements"])] if t.get("entitlements") else []) + \
                (["Info.plist"] if "INFOPLIST_FILE" in t["settings"] else []):
            if not s:
                continue
            f = oid("file", n, s)
            kind = "sourcecode.swift" if s.endswith(".swift") else "sourcecode.c.c" if s.endswith(".c") else "sourcecode.c.objc" if s.endswith(".m") else "text.plist.entitlements" if s.endswith(".entitlements") else "text.plist.xml"
            objs[f] = {"isa": "PBXFileReference", "lastKnownFileType": kind, "path": s, "sourceTree": '"<group>"'}
            children.append(f)
            if s.endswith((".swift", ".c", ".m")):
                b = oid("build", n, s)
                objs[b] = {"isa": "PBXBuildFile", "fileRef": f}
                files.append(b)
        objs[t["group"]] = {"isa": "PBXGroup", "children": children, "path": t["dir"], "sourceTree": '"<group>"'}
        groups.append(t["group"])
        objs[t["src_phase"]] = {"isa": "PBXSourcesBuildPhase", "buildActionMask": 2147483647, "files": files, "runOnlyForDeploymentPostprocessing": 0}
        objs[t["fw_phase"]] = {"isa": "PBXFrameworksBuildPhase", "buildActionMask": 2147483647, "files": [], "runOnlyForDeploymentPostprocessing": 0}
        objs[t["res_phase"]] = {"isa": "PBXResourcesBuildPhase", "buildActionMask": 2147483647, "files": res, "runOnlyForDeploymentPostprocessing": 0}
        cfgs = []
        for c in ("Debug", "Release"):
            cid = oid("cfg", n, c)
            s = {"PRODUCT_BUNDLE_IDENTIFIER": t["bundle"], "PRODUCT_NAME": "$(TARGET_NAME)", "SWIFT_VERSION": "5.0",
                 "IPHONEOS_DEPLOYMENT_TARGET": MIN_IOS, "TARGETED_DEVICE_FAMILY": "2", "SDKROOT": "iphoneos",
                 "CODE_SIGN_STYLE": "Automatic", "DEVELOPMENT_TEAM": TEAM, "MARKETING_VERSION": VERSION,
                 "CURRENT_PROJECT_VERSION": BUILD, "CODE_SIGN_ENTITLEMENTS": t["entitlements"],
                 "SUPPORTED_PLATFORMS": "iphoneos iphonesimulator", "SUPPORTS_MACCATALYST": "NO"}
            s.update(t["settings"])
            if c == "Debug":
                s.update({"SWIFT_OPTIMIZATION_LEVEL": "-Onone", "DEBUG_INFORMATION_FORMAT": "dwarf"})
            objs[cid] = {"isa": "XCBuildConfiguration", "buildSettings": s, "name": c}
            cfgs.append(cid)
        objs[t["cfg"]] = {"isa": "XCConfigurationList", "buildConfigurations": cfgs, "defaultConfigurationIsVisible": 0,
                          "defaultConfigurationName": "Release"}

    app, ext, host, uit = TARGETS
    for t in TARGETS:   # a target's own script, after its resources
        t["script_phase"] = None
        if t.get("script"):
            sp = oid("script", t["name"])
            objs[sp] = {"isa": "PBXShellScriptBuildPhase", "buildActionMask": 2147483647, "files": [], "inputPaths": [],
                        "outputPaths": [], "name": '"Instruments into the bundle"', "runOnlyForDeploymentPostprocessing": 0,
                        "shellPath": "/bin/sh", "shellScript": '"' + t["script"].replace('"', '\\"') + '"', "alwaysOutOfDate": 1}
            t["script_phase"] = sp
    # the extension embedded in the app, and built before it
    embed, embed_file = oid("embed"), oid("embed", "file")
    objs[embed_file] = {"isa": "PBXBuildFile", "fileRef": ext["prod"], "settings": {"ATTRIBUTES": ["RemoveHeadersOnCopy"]}}
    objs[embed] = {"isa": "PBXCopyFilesBuildPhase", "buildActionMask": 2147483647, "dstPath": '""', "dstSubfolderSpec": 13,
                   "files": [embed_file], "name": '"Embed Foundation Extensions"', "runOnlyForDeploymentPostprocessing": 0}
    proxy, dep = oid("proxy"), oid("dep")
    objs[proxy] = {"isa": "PBXContainerItemProxy", "containerPortal": root, "proxyType": 1, "remoteGlobalIDString": ext["id"], "remoteInfo": ext["name"]}
    objs[dep] = {"isa": "PBXTargetDependency", "target": ext["id"], "targetProxy": proxy}
    proxy2, dep2 = oid("proxy", "uit"), oid("dep", "uit")   # (the UI tests run against the app)
    objs[proxy2] = {"isa": "PBXContainerItemProxy", "containerPortal": root, "proxyType": 1, "remoteGlobalIDString": app["id"], "remoteInfo": app["name"]}
    objs[dep2] = {"isa": "PBXTargetDependency", "target": app["id"], "targetProxy": proxy2}
    for t in TARGETS:
        phases = [t["src_phase"], t["fw_phase"], t["res_phase"]] + ([t["script_phase"]] if t["script_phase"] else []) + ([embed] if t is app else [])
        objs[t["id"]] = {"isa": "PBXNativeTarget", "buildConfigurationList": t["cfg"], "buildPhases": phases, "buildRules": [],
                         "dependencies": [dep] if t is app else [dep2] if t is uit else [], "name": t["name"], "productName": t["name"],
                         "productReference": t["prod"], "productType": t["type"]}
    objs[products_group] = {"isa": "PBXGroup", "children": [t["prod"] for t in TARGETS], "name": "Products", "sourceTree": '"<group>"'}
    objs[main_group] = {"isa": "PBXGroup", "children": groups + [products_group], "sourceTree": '"<group>"'}
    pcfgs = []
    for c in ("Debug", "Release"):
        cid = oid("pcfg", c)
        objs[cid] = {"isa": "XCBuildConfiguration", "buildSettings": {"ALWAYS_SEARCH_USER_PATHS": "NO", "CLANG_ENABLE_MODULES": "YES",
                     "ENABLE_STRICT_OBJC_MSGSEND": "YES", "SWIFT_COMPILATION_MODE": "wholemodule" if c == "Release" else "singlefile",
                     "ONLY_ACTIVE_ARCH": "YES" if c == "Debug" else "NO"}, "name": c}
        pcfgs.append(cid)
    pcl = oid("pcfglist")
    objs[pcl] = {"isa": "XCConfigurationList", "buildConfigurations": pcfgs, "defaultConfigurationIsVisible": 0, "defaultConfigurationName": "Release"}
    objs[root] = {"isa": "PBXProject", "attributes": {"BuildIndependentTargetsInParallel": 1, "LastUpgradeCheck": 2700,
                  "TargetAttributes": {t["id"]: {"CreatedOnToolsVersion": "27.2", "DevelopmentTeam": TEAM} for t in TARGETS}},
                  "buildConfigurationList": pcl, "compatibilityVersion": '"Xcode 14.0"', "developmentRegion": "en",
                  "hasScannedForEncodings": 0, "knownRegions": ["en", "Base"], "mainGroup": main_group,
                  "productRefGroup": products_group, "projectDirPath": '""', "projectRoot": '""', "targets": [t["id"] for t in TARGETS]}

    out = os.path.join(HERE, "Pung.xcodeproj")
    os.makedirs(out, exist_ok=True)
    body = "// !$*UTF8*$!\n" + plist({"archiveVersion": 1, "classes": {}, "objectVersion": 56, "objects": objs, "rootObject": root}) + "\n"
    open(os.path.join(out, "project.pbxproj"), "w").write(body)
    # a shared scheme, so xcodebuild finds "Pung" without Xcode opening the project first
    sd = os.path.join(out, "xcshareddata", "xcschemes")
    os.makedirs(sd, exist_ok=True)
    ref = lambda t: (f'<BuildableReference BuildableIdentifier="primary" BlueprintIdentifier="{t["id"]}" BuildableName="{t["product"]}" '
                     f'BlueprintName="{t["name"]}" ReferencedContainer="container:Pung.xcodeproj"></BuildableReference>')
    open(os.path.join(sd, "Pung.xcscheme"), "w").write(f'''<?xml version="1.0" encoding="UTF-8"?>
<Scheme LastUpgradeVersion="2700" version="1.7">
   <BuildAction parallelizeBuildables="YES" buildImplicitDependencies="YES">
      <BuildActionEntries>
         <BuildActionEntry buildForTesting="YES" buildForRunning="YES" buildForProfiling="YES" buildForArchiving="YES" buildForAnalyzing="YES">
            {ref(app)}
         </BuildActionEntry>
      </BuildActionEntries>
   </BuildAction>
   <LaunchAction buildConfiguration="Debug" launchStyle="0" useCustomWorkingDirectory="NO" debugDocumentVersioning="YES">
      <BuildableProductRunnable runnableDebuggingMode="0">{ref(app)}</BuildableProductRunnable>
   </LaunchAction>
   <ArchiveAction buildConfiguration="Release" revealArchiveInOrganizer="YES"></ArchiveAction>
</Scheme>
''')
    open(os.path.join(sd, "HostTest.xcscheme"), "w").write(f'''<?xml version="1.0" encoding="UTF-8"?>
<Scheme LastUpgradeVersion="2700" version="1.7">
   <BuildAction parallelizeBuildables="YES" buildImplicitDependencies="YES">
      <BuildActionEntries>
         <BuildActionEntry buildForTesting="YES" buildForRunning="YES" buildForProfiling="NO" buildForArchiving="NO" buildForAnalyzing="YES">
            {ref(host)}
         </BuildActionEntry>
      </BuildActionEntries>
   </BuildAction>
</Scheme>
''')
    open(os.path.join(sd, "RackUITests.xcscheme"), "w").write(f'''<?xml version="1.0" encoding="UTF-8"?>
<Scheme LastUpgradeVersion="2700" version="1.7">
   <BuildAction parallelizeBuildables="YES" buildImplicitDependencies="YES">
      <BuildActionEntries>
         <BuildActionEntry buildForTesting="YES" buildForRunning="YES" buildForProfiling="NO" buildForArchiving="NO" buildForAnalyzing="NO">
            {ref(app)}
         </BuildActionEntry>
      </BuildActionEntries>
   </BuildAction>
   <TestAction buildConfiguration="Debug" selectedDebuggerIdentifier="" selectedLauncherIdentifier="" shouldUseLaunchSchemeArgsEnv="YES">
      <Testables>
         <TestableReference skipped="NO">
            {ref(uit)}
         </TestableReference>
      </Testables>
   </TestAction>
   <LaunchAction buildConfiguration="Debug" launchStyle="0" useCustomWorkingDirectory="NO" debugDocumentVersioning="YES">
      <BuildableProductRunnable runnableDebuggingMode="0">{ref(app)}</BuildableProductRunnable>
   </LaunchAction>
</Scheme>
''')
    print("wrote", os.path.relpath(out, os.path.join(HERE, "..")))


if __name__ == "__main__":
    main()
