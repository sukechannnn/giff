package git

import "fmt"

func GetFileDiffWithOptions(filePath string, repoRoot string, ignoreWhitespace bool) (string, error) {
	diff, err := pendingFileDiff(filePath, repoRoot, ignoreWhitespace)
	if err != nil {
		return "", fmt.Errorf("failed to execute git diff: %w", err)
	}
	return diff, nil
}

// pendingFileDiff returns the output of `git diff` for a file, with the
// arguments in extra such as --cached
func pendingFileDiff(filePath, repoRoot string, ignoreWhitespace bool, extra ...string) (string, error) {
	var opts []string
	if ignoreWhitespace {
		opts = append(opts, "-w")
	}
	return FileDiff(repoRoot, filePath, opts, func(opts []string, paths ...string) []string {
		// -c core.quotepath=false prevents escaping of multibyte filenames
		args := append([]string{"-c", "core.quotepath=false", "diff"}, extra...)
		args = append(args, opts...)
		// -- so it works even for deleted files
		return append(append(args, "--"), paths...)
	})
}
