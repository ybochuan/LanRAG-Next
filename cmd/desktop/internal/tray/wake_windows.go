package tray

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only an ordinary second launch may signal the owner. Commands such as
// --unify-database and genuine lock/permission errors must remain failures.
func CanWake(lockErr error, args []string) bool {
	return len(args) == 0 && errors.Is(lockErr, windows.ERROR_SHARING_VIOLATION)
}

// Local is the current logon session's object namespace. No window title,
// path, command line, URL or token crosses the activation boundary.
func wakeName(profile, sid string) string {
	key := sha256.Sum256([]byte(sid + "\x00" + strings.ToLower(filepath.Clean(profile))))
	return fmt.Sprintf("Local\\LanRAG.Lite.Wake.v1.%x", key)
}

func ownWake(profile string) (windows.Handle, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return 0, err
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;GA;;;" + sid + ")")
	if err != nil {
		return 0, err
	}
	sa := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	name := windows.StringToUTF16Ptr(wakeName(profile, sid))
	h, err := windows.CreateEvent(&sa, 0, 0, name)
	if err != nil {
		// An existing object is not ours, even with a matching name.
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return 0, err
	}
	return h, nil
}

func checkWake(profile string, activate bool) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	name := windows.StringToUTF16Ptr(wakeName(profile, user.User.Sid.String()))
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE|windows.READ_CONTROL, false, name)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return err
	}
	if owner == nil || !owner.Equals(user.User.Sid) {
		return windows.ERROR_ACCESS_DENIED
	}
	if activate {
		return windows.SetEvent(h)
	}
	return nil
}

// Wake tolerates the small interval between opening desktop.lock and creating
// the event. The event retains one wake-up even while Core is still starting.
func Wake(profile string) bool {
	for attempt := 0; ; attempt++ {
		err := checkWake(profile, true)
		if attempt == 5 || !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return err == nil
		}
		time.Sleep(100 * time.Millisecond)
	}
}
