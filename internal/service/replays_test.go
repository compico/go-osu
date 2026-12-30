package service

import "testing"

func TestParseReplayName(t *testing.T) {
	rf, ok := parseReplayName("008920e1ae99069dc03978ea8cc805a2-134240454743153651")
	if !ok || rf.filetime != 134240454743153651 || rf.md5.String() != "008920e1ae99069dc03978ea8cc805a2" {
		t.Fatalf("%+v %v", rf, ok)
	}
	for _, bad := range []string{"", "readme", "zz-134240454743153651", "008920e1ae99069dc03978ea8cc805a2-", "008920e1ae99069dc03978ea8cc805a2-x", "008920e1ae99069dc03978ea8cc805a2"} {
		if _, ok := parseReplayName(bad); ok {
			t.Errorf("%q is not a replay name", bad)
		}
	}
}
