# Pre-release VM tests · Windows 10

Part of the [pre-release VM tests](../release-vm-tests.md). Run S21 for stable releases.

## S21 Windows 10 first start

Use `Win10-Test` (Windows 10 22H2 Enterprise evaluation, zh-CN) with Defender and SmartScreen at their defaults. Revert to `Win10-Updated`. No game is needed.

| Added | Row (specification) | How to test in the VM | Checks already done |
| --- | --- | --- | --- |
| 2026-12-28 | **S21** Windows 10 first start (17 §5, 16 §2.15) | Download the release ZIP in Edge so it carries the mark of the web. Extract it to Downloads with Explorer and double-click `RimArcho.exe`. If SmartScreen appears, choose More info › Run anyway. Check that the first-run guide opens and `archo.exe version` prints the version in cmd. Repeat as a standard user and with Run as administrator, with a person answering UAC. | On 2026-11-24 with 1.1.2 from GitHub, both `Win10-Clean` (19045.2006) and `Win10-Updated` (19045.6456) opened the guide by double-click and ShellExecute. The version command worked. No Defender detection or CodeIntegrity event appeared. Only denying execute permission on the file reproduced “Windows cannot access the specified device, path, or file” before SmartScreen. The standard-user and Run as administrator cases were not tested. |
