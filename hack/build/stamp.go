//go:build ignore

// Copyright 2026 PolitePixels Limited
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// This project stands against fascism, authoritarianism, and all forms of
// oppression. We built this to empower people, not to enable those who would
// strip others of their rights and dignity.

// Command stamp fills a fixed-width linker string before Go finalises a controlled CLI.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// main stamps the linked executable named on the command line.
func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "usage: stamp linked-image placeholder go-executable temporary-build-id")
		os.Exit(2)
	}
	if err := stamp(os.Args[1], os.Args[2], os.Args[3], os.Args[4]); err != nil {
		fmt.Fprintf(os.Stderr, "stamping %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

// stamp hashes a finalised copy of the single canonical link. The original retains the
// temporary build ID the Go driver needs to finalise and sign the stamped file itself.
//
// Takes imageName (string) which names the linked executable.
// Takes placeholder (string) which identifies the fixed-width linker string to replace.
// Takes goTool (string) which names the Go tool used to finalize the build ID.
// Takes buildID (string) which identifies the temporary build in the executable.
//
// Returns error when the executable cannot be validated, finalized or stamped.
func stamp(imageName, placeholder, goTool, buildID string) error {
	if len(placeholder) != hex.EncodedLen(sha256.Size) || buildID == "" {
		return fmt.Errorf("missing fixed-width stamp or Go linker build ID")
	}
	image, err := os.ReadFile(imageName)
	if err != nil {
		return err
	}
	if !bytes.Contains(image, []byte(buildID)) {
		return fmt.Errorf("temporary Go linker build ID absent")
	}
	terminated := append([]byte(placeholder), 0)
	offset := bytes.Index(image, terminated)
	if offset < 0 || bytes.Index(image[offset+1:], terminated) >= 0 {
		return fmt.Errorf("expected exactly one NUL-terminated generation identity placeholder")
	}
	canonical, err := os.CreateTemp(filepath.Dir(imageName), ".sgl-canonical-*")
	if err != nil {
		return err
	}
	defer os.Remove(canonical.Name())
	if _, err = canonical.Write(image); err != nil {
		_ = canonical.Close()
		return err
	}
	if err = canonical.Close(); err != nil {
		return err
	}

	cmd := exec.Command(goTool, "tool", "buildid", "-w", canonical.Name())
	if b, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("finalising canonical build ID: %w: %s", err, b)
	}
	input, err := os.Open(canonical.Name())
	if err != nil {
		return err
	}
	digest := sha256.New()
	_, err = io.Copy(digest, input)
	closeErr := input.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	output, err := os.OpenFile(imageName, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = output.WriteAt([]byte(hex.EncodeToString(digest.Sum(nil))), int64(offset))
	closeErr = output.Close()
	if err != nil {
		return err
	}
	return closeErr
}
