package engine

import "path/filepath"

// ResolveLocalMediaSubpath is the project's media directory, relative to its
// root: media_path when set, else the framework's own.
func ResolveLocalMediaSubpath(cfg Config) string {
	if cfg.MediaPath != "" {
		return cfg.MediaPath
	}
	return ResolveFrameworkLocalMediaSubpath(cfg.Framework)
}

func ResolveLocalMediaPath(cfg Config, root string) string {
	return filepath.Join(root, filepath.FromSlash(ResolveLocalMediaSubpath(cfg)))
}
