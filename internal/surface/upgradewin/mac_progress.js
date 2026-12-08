// RimArcho's database-upgrade progress window on macOS (16 §8.1), run by osascript -l JavaScript
// with the title and text as arguments. It reads zenity's progress protocol on its input: a
// "# text" line sets the text, a number line sets the bar (percent); 100 or the end of the
// input closes the window. There is no cancel button, as on Windows and Linux.
ObjC.import("Cocoa");

function shown(win) {} // replaced by the screenshot harness

function run(argv) {
	const app = $.NSApplication.sharedApplication;
	app.setActivationPolicy($.NSApplicationActivationPolicyAccessory);
	const win = $.NSPanel.alloc.initWithContentRectStyleMaskBackingDefer(
		$.NSMakeRect(0, 0, 420, 100), $.NSWindowStyleMaskTitled, $.NSBackingStoreBuffered, false);
	win.title = argv[0] || "RimArcho";
	const label = $.NSTextField.wrappingLabelWithString(argv[1] || "");
	label.frame = $.NSMakeRect(20, 42, 380, 40);
	const bar = $.NSProgressIndicator.alloc.initWithFrame($.NSMakeRect(20, 18, 380, 20));
	bar.minValue = 0;
	bar.maxValue = 100;
	bar.indeterminate = false; // at 0 until the first percent line, as zenity's
	win.contentView.addSubview(label);
	win.contentView.addSubview(bar);
	win.center;
	win.makeKeyAndOrderFront(null);
	app.activateIgnoringOtherApps(true);
	shown(win);

	let pending = "";
	const apply = (line) => {
		if (line.startsWith("#")) {
			label.stringValue = line.slice(1).trim();
			return true;
		}
		const pct = Number(line.trim());
		if (line.trim() === "" || isNaN(pct)) return true;
		if (pct >= 100) return false;
		bar.doubleValue = pct;
		return true;
	};
	const input = $.NSFileHandle.fileHandleWithStandardInput;
	ObjC.registerSubclass({
		name: "RimArchoProgressReader",
		methods: {
			"read:": {
				types: ["void", ["id"]],
				implementation: function (note) {
					const data = note.userInfo.objectForKey($.NSFileHandleNotificationDataItem);
					if (data.length === 0) return app.terminate(null);
					pending += $.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding).js;
					const lines = pending.split("\n");
					pending = lines.pop();
					for (const line of lines) {
						if (!apply(line)) return app.terminate(null);
					}
					shown(win);
					input.readInBackgroundAndNotify;
				},
			},
		},
	});
	const reader = $.RimArchoProgressReader.alloc.init;
	$.NSNotificationCenter.defaultCenter.addObserverSelectorNameObject(
		reader, "read:", $.NSFileHandleReadCompletionNotification, input);
	input.readInBackgroundAndNotify;
	app.run;
}
