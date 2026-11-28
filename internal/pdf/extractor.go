package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"time"
)

// ExtractLayoutText extracts layout-preserved text from a PDF byte slice using pdftotext -layout via stdin/stdout.
func ExtractLayoutText(ctx context.Context, pdfBytes []byte) (string, error) {
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		return "", fmt.Errorf("invalid PDF header")
	}

	execCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(execCtx, "pdftotext", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(pdfBytes)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %w (%s)", err, stderr.String())
	}
	return stdout.String(), nil
}
