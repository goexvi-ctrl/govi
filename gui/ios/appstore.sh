#!/bin/sh
# Build GoVi for iPad for the App Store: archive the app, sign it for
# distribution, and either leave the .ipa here or send it to App Store Connect,
# where it appears under TestFlight.
#
#   ./gui/ios/appstore.sh           # archive and export build/appstore/GoVi.ipa
#   ./gui/ios/appstore.sh upload    # archive and upload
#
# The version comes from the Version file. App Store Connect takes each build
# number of a version once, so the number is the count of commits up to HEAD;
# GOVI_IOS_BUILD sets another. The tree must have no uncommitted changes to
# tracked files, so that a build can be traced to its commit.
#
# Signing is Xcode's automatic signing. It uses the account that Xcode is
# signed in to or, when these three are set, an App Store Connect API key:
#   ASC_KEY        path of the key (.p8)
#   ASC_KEY_ID     its key ID
#   ASC_ISSUER     the issuer ID
# An upload also needs the app's record in App Store Connect to exist.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

case "${1:-export}" in
export) destination=export ;;
upload) destination=upload ;;
*)
	echo "usage: $0 [upload]" >&2
	exit 1
	;;
esac

if ! git -C "$root" diff --quiet HEAD --; then
	echo "$0: commit or stash the changes to tracked files first" >&2
	exit 1
fi

version=$(cat "$root/Version")
version=${version#v}
number=${GOVI_IOS_BUILD:-$(git -C "$root" rev-list --count HEAD)}
out="$here/build/appstore"
archive="$out/GoVi.xcarchive"
rm -rf "$out"
mkdir -p "$out"

set -- -allowProvisioningUpdates
if [ -n "${ASC_KEY:-}" ]; then
	set -- "$@" -authenticationKeyPath "$ASC_KEY" \
		-authenticationKeyID "$ASC_KEY_ID" \
		-authenticationKeyIssuerID "$ASC_ISSUER"
fi

echo ">> archive GoVi $version ($number)"
xcodebuild -quiet -project "$here/GoVi.xcodeproj" -scheme GoVi \
	-configuration Release -destination generic/platform=iOS \
	-derivedDataPath "$out/derived" -archivePath "$archive" \
	MARKETING_VERSION="$version" CURRENT_PROJECT_VERSION="$number" \
	"$@" archive

cat >"$out/ExportOptions.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>method</key>
	<string>app-store-connect</string>
	<key>destination</key>
	<string>$destination</string>
	<key>signingStyle</key>
	<string>automatic</string>
	<key>manageAppVersionAndBuildNumber</key>
	<false/>
	<key>uploadSymbols</key>
	<true/>
</dict>
</plist>
EOF

echo ">> $destination"
xcodebuild -exportArchive -archivePath "$archive" \
	-exportOptionsPlist "$out/ExportOptions.plist" -exportPath "$out" "$@"

if [ "$destination" = export ]; then
	echo "==> done: $out/GoVi.ipa"
else
	echo "==> uploaded GoVi $version ($number)"
fi
