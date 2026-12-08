package app

import (
	"reflect"
	"testing"
)

// TestRule09ProtonDataArgs: a Proton game gets its data and log folders as Wine paths on
// drive Z: (09 §2), in both argument forms; relative and Windows paths and other arguments
// are left as they are.
func TestRule09ProtonDataArgs(t *testing.T) {
	got := protonDataArgs([]string{
		"-savedatafolder=/home/me/.local/share/RimArcho/userdata/main/", "-logfile", "/home/me/x y/Player.log",
		"-SaveDataFolder", "/mnt/data//saves", "-savedatafolder=elsewhere", "-savedatafolder=C:\\data", "-popupwindow", "/not/a/data/arg",
	})
	want := []string{
		`-savedatafolder=Z:\home\me\.local\share\RimArcho\userdata\main`, "-logfile", `Z:\home\me\x y\Player.log`,
		"-SaveDataFolder", `Z:\mnt\data\saves`, "-savedatafolder=elsewhere", "-savedatafolder=C:\\data", "-popupwindow", "/not/a/data/arg",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	if out := protonDataArgs([]string{"-logfile"}); !reflect.DeepEqual(out, []string{"-logfile"}) {
		t.Fatalf("a trailing flag: %q", out)
	}
}
