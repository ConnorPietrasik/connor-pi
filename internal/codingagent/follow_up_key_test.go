package codingagent

// hostFollowUpInput is the legacy terminal input for the default
// app.message.followUp key.
func hostFollowUpInput() string {
	key := keybindingDefinitions()["app.message.followUp"].DefaultKeys[0]
	if key == "alt+enter" {
		return "\x1b\r"
	}
	return keyIDInputs[KeyID(key)][0]
}

// hostKittyFollowUpInput is the Kitty-protocol input for the default
// app.message.followUp key.
func hostKittyFollowUpInput() string {
	if keybindingDefinitions()["app.message.followUp"].DefaultKeys[0] == "alt+enter" {
		return "\x1b[13;3u"
	}
	return "\x1b[113;5u"
}

// hostCycleBackwardInput is the terminal input for the default
// app.model.cycleBackward key.
func hostCycleBackwardInput() string {
	if keybindingDefinitions()["app.model.cycleBackward"].DefaultKeys[0] == "shift+ctrl+p" {
		return "\x1b[112;6u"
	}
	return "\x1bp"
}
