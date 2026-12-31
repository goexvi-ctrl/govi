#!/bin/sh
# Build GoVi.app for iPadOS: the govi engine cross-compiled to an iOS c-archive
# plus the Swift UIKit host in gui/ios.
#
#   ./gui/ios/build.sh            # simulator build (arm64, ad-hoc signed)
#   ./gui/ios/build.sh device     # device build (arm64; sign with CODESIGN_ID)
#
# Requirements: a Go toolchain and full Xcode (the iOS SDKs; the Command Line
# Tools alone are not enough). Produces gui/build/ios/<target>/GoVi.app.
#
# The simulator app installs with:
#   xcrun simctl install <udid> gui/build/ios/sim/GoVi.app
# A device install additionally needs a real signing identity and provisioning
# profile; set CODESIGN_ID (and embed a profile) or sign in your own pipeline.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

target=${1:-sim}
IOS_MIN=${GOVI_IOS_MIN:-16.0}

case "$target" in
sim)
	sdk=iphonesimulator
	triple="arm64-apple-ios$IOS_MIN-simulator"
	minflag="-mios-simulator-version-min=$IOS_MIN"
	platform=iPhoneSimulator
	;;
device)
	sdk=iphoneos
	triple="arm64-apple-ios$IOS_MIN"
	minflag="-miphoneos-version-min=$IOS_MIN"
	platform=iPhoneOS
	;;
*)
	echo "usage: $0 [sim|device]" >&2
	exit 1
	;;
esac

sdkpath=$(xcrun --sdk "$sdk" --show-sdk-path)
clang=$(xcrun --sdk "$sdk" -f clang)
build="$root/gui/build/ios"
out="$build/$target"
app="$out/GoVi.app"
mkdir -p "$out"

echo ">> libgovi ($target)"
(cd "$root" && CGO_ENABLED=1 GOOS=ios GOARCH=arm64 \
	CC="$clang -isysroot $sdkpath -arch arm64 $minflag" \
	go build -ldflags "$("$root/scripts/version-ldflags.sh")" \
	-buildmode=c-archive -o "$out/libgovi.a" ./gui/bridge)
cp "$out/libgovi.h" "$build/libgovi.h"

# The simulator takes entitlements (the app group) from a section of the
# binary; on a device they come with the signature. (No spaces allowed in the
# path: the options are split into words.)
entitle=""
if [ "$target" = sim ]; then
	cp "$here/GoVi.entitlements" "$out/GoVi.entitlements"
	entitle="-Xlinker -sectcreate -Xlinker __TEXT -Xlinker __entitlements -Xlinker $out/GoVi.entitlements"
fi

echo ">> GoVi ($target)"
swiftc -O -target "$triple" -sdk "$sdkpath" \
	-module-name GoVi \
	-import-objc-header "$here/Bridging.h" \
	-I "$build" \
	"$here"/*.swift "$here/share/SharedInbox.swift" "$root/gui/macos/ColorCatalog.swift" \
	"$out/libgovi.a" \
	-framework UIKit -framework CoreFoundation -framework Security \
	$entitle -o "$out/GoVi"

echo ">> GoViShare ($target)"
swiftc -O -target "$triple" -sdk "$sdkpath" \
	-module-name GoViShare -parse-as-library -application-extension \
	"$here"/share/*.swift \
	-framework UIKit -Xlinker -e -Xlinker _NSExtensionMain \
	$entitle -o "$out/GoViShare"

echo ">> GoVi.app ($target)"
rm -rf "$app"
mkdir -p "$app"
cp "$out/GoVi" "$app/GoVi"
cp "$here/Info.plist" "$app/Info.plist"
# Shown by the Licenses screen (LicensesViewController.swift).
cp "$root/LICENSE" "$root/LICENSE.nvi" "$root/THIRD_PARTY_LICENSES" "$app/"
cp "$here/PrivacyInfo.xcprivacy" "$app/"

version=$(cat "$root/Version")
pb() { /usr/libexec/PlistBuddy -c "$1" "$app/Info.plist"; }
# The source plist uses Xcode build-setting variables; resolve them here.
# UIDeviceFamily (iPad) is Xcode's TARGETED_DEVICE_FAMILY there, ours here.
pb "Add :UIDeviceFamily array" 2>/dev/null || true
pb "Add :UIDeviceFamily:0 integer 2" 2>/dev/null || pb "Set :UIDeviceFamily:0 2"
pb "Set :CFBundleExecutable GoVi"
pb "Set :CFBundleIdentifier io.github.goexvi-ctrl.govi"
pb "Set :CFBundleName GoVi"
pb "Set :CFBundleShortVersionString $version"
pb "Set :CFBundleVersion $version"
pb "Add :MinimumOSVersion string $IOS_MIN" 2>/dev/null || pb "Set :MinimumOSVersion $IOS_MIN"
pb "Add :CFBundleSupportedPlatforms array" 2>/dev/null || true
pb "Add :CFBundleSupportedPlatforms:0 string $platform" 2>/dev/null \
	|| pb "Set :CFBundleSupportedPlatforms:0 $platform"
pb "Add :DTPlatformName string $sdk" 2>/dev/null || pb "Set :DTPlatformName $sdk"

# The share extension, with the same version and platform keys.
appex="$app/PlugIns/GoViShare.appex"
mkdir -p "$appex"
cp "$out/GoViShare" "$appex/GoViShare"
cp "$here/share/Info.plist" "$appex/Info.plist"
xpb() { /usr/libexec/PlistBuddy -c "$1" "$appex/Info.plist"; }
xpb "Set :CFBundleExecutable GoViShare"
xpb "Set :CFBundleIdentifier io.github.goexvi-ctrl.govi.share"
xpb "Set :CFBundleName GoViShare"
xpb "Set :CFBundleShortVersionString $version"
xpb "Set :CFBundleVersion $version"
xpb "Add :UIDeviceFamily array"
xpb "Add :UIDeviceFamily:0 integer 2"
xpb "Add :MinimumOSVersion string $IOS_MIN"
xpb "Add :CFBundleSupportedPlatforms array"
xpb "Add :CFBundleSupportedPlatforms:0 string $platform"
xpb "Add :DTPlatformName string $sdk"

# App icons: legacy CFBundleIconFiles entries resized from the asset catalog's
# icon (the repo icon.png with its corners filled in, as iPadOS wants it).
icon="$here/Assets.xcassets/AppIcon.appiconset/AppIcon1024.png"
if command -v sips >/dev/null 2>&1; then
	sips -z 152 152 "$icon" --out "$app/AppIcon76x76@2x.png" >/dev/null
	sips -z 167 167 "$icon" --out "$app/AppIcon83.5x83.5@2x.png" >/dev/null
	pb "Add :CFBundleIcons dict" 2>/dev/null || true
	pb "Add :CFBundleIcons:CFBundlePrimaryIcon dict" 2>/dev/null || true
	pb "Add :CFBundleIcons:CFBundlePrimaryIcon:CFBundleIconFiles array" 2>/dev/null || true
	pb "Add :CFBundleIcons:CFBundlePrimaryIcon:CFBundleIconFiles:0 string AppIcon76x76" 2>/dev/null || true
	pb "Add :CFBundleIcons:CFBundlePrimaryIcon:CFBundleIconFiles:1 string AppIcon83.5x83.5" 2>/dev/null || true
fi

if [ "$target" = sim ]; then
	codesign --force --sign - "$appex"
	codesign --force --sign - "$app"
else
	if [ -n "${CODESIGN_ID:-}" ]; then
		codesign --force --sign "$CODESIGN_ID" --entitlements "$here/GoVi.entitlements" "$appex"
		codesign --force --sign "$CODESIGN_ID" --entitlements "$here/GoVi.entitlements" "$app"
	else
		echo "note: device app left unsigned; set CODESIGN_ID to sign" >&2
	fi
fi

echo "==> done: $app"
