package git

import "fmt"

func GetStagedDiffWithOptions(filePath string, repoRoot string, ignoreWhitespace bool) (string, error) {
	diff, err := pendingFileDiff(filePath, repoRoot, ignoreWhitespace, "--cached")
	if err != nil {
		return "", fmt.Errorf("failed to execute git diff --cached: %w", err)
	}
	return diff, nil
}
