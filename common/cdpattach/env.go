// SPDX-License-Identifier: Apache-2.0

package cdpattach

import "fmt"

// UserDataDirEnv names the Chrome user data directory a collector attaches
// through. Unset means Chrome's default directory under HOME; set and empty
// is refused.
const UserDataDirEnv = "KNOWLEDGE_CHROME_USER_DATA_DIR"

// homeEnv is the variable the default directory is read under.
const homeEnv = "HOME"

// UserDataDir resolves the Chrome user data directory from lookup (os.LookupEnv
// in a collector): UserDataDirEnv when set and non-empty, Chrome's default
// under HOME when it is unset. Set and empty, and unset with no HOME, are
// errors naming the variables.
func UserDataDir(lookup func(string) (string, bool)) (string, error) {
	if dir, ok := lookup(UserDataDirEnv); ok {
		if dir == "" {
			return "", fmt.Errorf("%s is set and empty: set it to the user data directory of the Chrome you are signed in with, or unset it to use Chrome's default", UserDataDirEnv)
		}
		return dir, nil
	}
	home, ok := lookup(homeEnv)
	if !ok || home == "" {
		return "", fmt.Errorf("neither %s nor %s is set: set %s to the user data directory of the Chrome you are signed in with", UserDataDirEnv, homeEnv, UserDataDirEnv)
	}
	return DefaultUserDataDir(home)
}
