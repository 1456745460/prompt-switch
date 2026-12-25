BUILD = .build
SDK ?= $(shell xcode-select -p)/SDKs/MacOSX.sdk
SWIFT = xcrun swiftc -sdk $(SDK) -target $(shell uname -m)-apple-macosx14.0 -swift-version 5
CORE = Sources/Files.swift Sources/Library.swift
APP = Prompt Switch.app/Contents

.PHONY: test app
test:
	@mkdir -p $(BUILD)
	$(SWIFT) $(CORE) Tests/main.swift -o $(BUILD)/tests
	$(BUILD)/tests

app:
	@mkdir -p "$(APP)/MacOS" "$(APP)/Resources" $(BUILD)/AppIcon.iconset
	$(SWIFT) -O -whole-module-optimization Sources/*.swift -o "$(APP)/MacOS/PromptSwitch"
	cp Info.plist "$(APP)/Info.plist"
	xcrun swift -sdk $(SDK) Tools/Icon.swift
	iconutil -c icns $(BUILD)/AppIcon.iconset -o "$(APP)/Resources/AppIcon.icns"
	codesign --force --sign - "Prompt Switch.app"
