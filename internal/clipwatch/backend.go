package clipwatch

import "errors"

var errNoOsascript = errors.New("osascript not found on PATH")

// pickBackend chooses the Linux clipboard tool from the session environment
// and the tools installed. Wayland wins over X11 when both are set.
func pickBackend(getenv func(string) string, has func(string) bool) (string, error) {
	if getenv("WAYLAND_DISPLAY") != "" && has("wl-paste") {
		return "wl-paste", nil
	}
	if getenv("DISPLAY") != "" {
		for _, tool := range []string{"xclip", "xsel"} {
			if has(tool) {
				return tool, nil
			}
		}
	}
	switch {
	case getenv("WAYLAND_DISPLAY") != "":
		return "", errors.New("no clipboard tool: install wl-clipboard (wl-paste)")
	case getenv("DISPLAY") != "":
		return "", errors.New("no clipboard tool: install xclip (or xsel)")
	}
	return "", errors.New("no graphical session: WAYLAND_DISPLAY and DISPLAY are both unset")
}
