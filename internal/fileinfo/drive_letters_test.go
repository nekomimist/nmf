package fileinfo

import "testing"

func TestMissingDrive(t *testing.T) {
	const mounted DriveLetters = 1 << ('C' - 'A')
	for _, tc := range []struct{ path, want string }{
		{`C:\`, ""},
		{"c:/deleted/folder", ""},
		{`G:\`, "G:"},
		{"g:/folder", "G:"},
		{ArchiveDisplayPath("g:/test.zip", "docs"), "G:"},
		{ArchiveDisplayPath("g:/extensionless", "docs"), "G:"},
		{ArchiveDisplayPath("smb://server/share/extensionless", "docs"), ""},
		{`\\server\share\G:\docs`, ""},
		{"smb://server/share", ""},
		{"/media/G:/folder", ""},
		{"relative", ""},
	} {
		if got := mounted.MissingDrive(tc.path); got != tc.want {
			t.Errorf("MissingDrive(%q) = %q, want %q", tc.path, got, tc.want)
		}
		if got := DriveLetters(0).MissingDrive(tc.path); got != "" {
			t.Errorf("unknown assignments hid %q", tc.path)
		}
	}
}
