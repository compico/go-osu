package service

import "errors"

// ResolveGamePath returns the osu! folder: the configured one, or the one that
// is detected when none is configured, in the form the service uses.
func ResolveGamePath(configured string) (string, error) {
	path := configured
	if path == "" {
		var err error
		if path, err = detectGamePath(); err != nil {
			return "", err
		}
	}
	if path = normalizeGamePath(path); path == "" {
		return "", errors.New("game path is empty")
	}
	return path, nil
}
