// RimArcho's startup error box on macOS (16 §8.1), run by osascript -l JavaScript with the
// title and text as arguments; it returns when the box is closed.
ObjC.import("Cocoa");

function shown(win) {} // replaced by the screenshot harness

function run(argv) {
	const app = $.NSApplication.sharedApplication;
	app.setActivationPolicy($.NSApplicationActivationPolicyAccessory);
	const alert = $.NSAlert.alloc.init;
	alert.alertStyle = $.NSAlertStyleWarning;
	alert.icon = $.NSImage.imageNamed("NSCaution"); // the system's, without osascript's badge
	alert.messageText = argv[0] || "RimArcho";
	alert.informativeText = argv[1] || "";
	alert.layout;
	app.activateIgnoringOtherApps(true);
	shown(alert.window);
	alert.runModal;
}
