package fileinfo

import "strings"

// DriveLetters is a snapshot of Windows drive-letter assignments. A zero mask
// means enumeration was unavailable, including on platforms without letters.
type DriveLetters uint32

// MissingDrive returns the absent drive (e.g. "G:") for a local display path.
// UNC and SMB paths have no drive letter. Archive members inherit the drive
// of their backing file, including archives with an encoded outer path.
func (drives DriveLetters) MissingDrive(path string) string {
	if drives == 0 {
		return ""
	}
	if strings.HasPrefix(path, explicitArchivePrefix) {
		path, _ = archiveBoundary(path)
	}
	if len(path) < 3 || path[1] != ':' || (path[2] != '/' && path[2] != '\\') {
		return ""
	}
	letter := path[0]
	if letter >= 'a' && letter <= 'z' {
		letter -= 'a' - 'A'
	}
	if letter < 'A' || letter > 'Z' || drives&(1<<(letter-'A')) != 0 {
		return ""
	}
	return string(letter) + ":"
}
