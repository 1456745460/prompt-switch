BUILD = .build
SDK ?= $(shell xcode-select -p)/SDKs/MacOSX.sdk
SWIFT = xcrun swiftc -sdk $(SDK) -target $(shell uname -m)-apple-macosx14.0 -swift-version 5
APP = Prompt Switch.app/Contents
VERSION := $(shell /usr/libexec/PlistBuddy -c "Print :CFBundleShortVersionString" Info.plist)
ARCH ?= $(shell uname -m)
ZIP := downloads/Prompt-Switch-$(VERSION)-$(ARCH).zip

.PHONY: test app dist
test:
	@mkdir -p $(BUILD)
	$(SWIFT) -D TESTING Sources/*.swift Tests/main.swift -o $(BUILD)/tests
	$(BUILD)/tests

app:
	@mkdir -p "$(APP)/MacOS" "$(APP)/Resources" $(BUILD)/AppIcon.iconset
	$(SWIFT) -O -whole-module-optimization Sources/*.swift -o "$(APP)/MacOS/PromptSwitch"
	cp Info.plist "$(APP)/Info.plist"
	xcrun swift -sdk $(SDK) Tools/Icon.swift
	iconutil -c icns $(BUILD)/AppIcon.iconset -o "$(APP)/Resources/AppIcon.icns"
	codesign --force --sign - "Prompt Switch.app"

dist: app
	@mkdir -p downloads
	rm -f "$(ZIP)"
	zip -r -y -q "$(ZIP)" "Prompt Switch.app" -x "*.DS_Store"
	shasum -a 256 "$(ZIP)"
