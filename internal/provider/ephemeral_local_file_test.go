// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	r "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestEphemeralLocalFile_ResultAttributes(t *testing.T) {
	f := filepath.Join(t.TempDir(), "local_file")

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: testAccConfigEphemeralLocalFileContent("This is some content", f),
				ConfigStateChecks: []statecheck.StateCheck{
					// The checksums are those of "This is some content".
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data"), knownvalue.ObjectExact(map[string]knownvalue.Check{
						"filename":             knownvalue.StringExact(f),
						"content":              knownvalue.StringExact("This is some content"),
						"content_base64":       knownvalue.Null(),
						"source":               knownvalue.Null(),
						"file_permission":      knownvalue.StringExact("0700"),
						"directory_permission": knownvalue.StringExact("0700"),
						"content_md5":          knownvalue.StringExact("ee428920507e39e8d89c2cabe6641b67"),
						"content_sha1":         knownvalue.StringExact("f3705a38abd5d2bd1f4fecda606d216216c536b1"),
						"content_sha256":       knownvalue.StringExact("d68e560efbe6f20c31504b2fc1c6d3afa1f58b8ee293ad3311939a5fd5059a12"),
						"content_base64sha256": knownvalue.StringExact("1o5WDvvm8gwxUEsvwcbTr6H1i47ik60zEZOaX9UFmhI="),
						"content_sha512":       knownvalue.StringExact("217150cec0dac8ba2d640eeb80f12407c3b9362650e716bc568fcd2cca0fd951db25fd4aa0aefa6454803697ecb74fd3dc8b36bd2c2e5a3a3ac2456e3017728d"),
						"content_base64sha512": knownvalue.StringExact("IXFQzsDayLotZA7rgPEkB8O5NiZQ5xa8Vo/NLMoP2VHbJf1KoK76ZFSANpfst0/T3Is2vSwuWjo6wkVuMBdyjQ=="),
					})),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func testAccConfigEphemeralLocalFileContent(content, filename string) string {
	return fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = %[1]q
	filename = %[2]q
}

provider "echo" {
	data = ephemeral.local_file.file
}

resource "echo" "local_file" {}
`, content, filename)
}

// The file only exists while the ephemeral resource is open, so these tests
// use the `local_command` ephemeral resource to inspect it during that window.
// Referencing `ephemeral.local_file.file.filename` ensures it is opened first.

// createPrintFileScript returns the path of a script that prints the file
// named by its first argument.
func createPrintFileScript(t *testing.T) string {
	t.Helper()
	return createEphemeralTestScript(t, `#!/bin/bash
cat "$1"
`)
}

func TestEphemeralLocalFile_ContentWrittenWhileOpen(t *testing.T) {
	printFileScript := createPrintFileScript(t)

	sourceFilePath := filepath.Join(t.TempDir(), "source_file")
	if err := createSourceFile(sourceFilePath, "This is some source content"); err != nil {
		t.Fatal(err)
	}

	testCases := map[string]struct {
		input    string
		expected string
	}{
		"content": {
			input:    `content = "This is some content"`,
			expected: "This is some content",
		},
		"content_base64": {
			input:    `content_base64 = "VGhpcyBpcyBzb21lIGJhc2U2NCBjb250ZW50"`,
			expected: "This is some base64 content",
		},
		"source": {
			input:    fmt.Sprintf("source = %q", sourceFilePath),
			expected: "This is some source content",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "local_file")

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	%[1]s
	filename = %[2]q
}

ephemeral "local_command" "read" {
	command   = "bash"
	arguments = [%[3]q, ephemeral.local_file.file.filename]
}

provider "echo" {
	data = ephemeral.local_command.read.stdout
}

resource "echo" "local_file" {}
`, testCase.input, f, printFileScript),
						ConfigStateChecks: []statecheck.StateCheck{
							statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data"), knownvalue.StringExact(testCase.expected)),
						},
						Check: checkFileDeleted(f),
					},
				},
				CheckDestroy: checkFileDeleted(f),
			})
		})
	}
}

func TestEphemeralLocalFile_FilePermissionApplied(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permissions are not supported on Windows")
	}

	testCases := map[string]struct {
		input string
		// mode is the permission as find expects it, reported is the value
		// of the file_permission attribute.
		mode     string
		reported string
	}{
		"default": {
			input:    "",
			mode:     "700",
			reported: "0700",
		},
		"explicit": {
			input:    `file_permission = "0600"`,
			mode:     "600",
			reported: "0600",
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "local_file")

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
	%[2]s
}

# find prints the path only if the mode is exactly the one given.
ephemeral "local_command" "perm" {
	command   = "find"
	arguments = [ephemeral.local_file.file.filename, "-perm", %[3]q]
}

provider "echo" {
	data = {
		perm            = trimspace(ephemeral.local_command.perm.stdout)
		file_permission = ephemeral.local_file.file.file_permission
	}
}

resource "echo" "local_file" {}
`, f, testCase.input, testCase.mode),
						ConfigStateChecks: []statecheck.StateCheck{
							statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("perm"), knownvalue.StringExact(f)),
							statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("file_permission"), knownvalue.StringExact(testCase.reported)),
						},
						Check: checkFileDeleted(f),
					},
				},
				CheckDestroy: checkFileDeleted(f),
			})
		})
	}
}

func TestEphemeralLocalFile_CloseReportsDeleteFailure(t *testing.T) {
	// A non-empty directory at the destination cannot be removed, even when
	// the tests run as root.
	replaceScript := createEphemeralTestScript(t, `#!/bin/bash
rm "$1" && mkdir -p "$1/child"
`)
	f := filepath.Join(t.TempDir(), "local_file")

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
}

ephemeral "local_command" "replace" {
	command   = "bash"
	arguments = [%[2]q, ephemeral.local_file.file.filename]
}

provider "echo" {
	data = ephemeral.local_command.replace.exit_code
}

resource "echo" "local_file" {}
`, f, replaceScript),
				ExpectError: regexp.MustCompile(`Delete ephemeral local file error`),
			},
		},
	})
}

func TestEphemeralLocalFile_CloseIgnoresMissingFile(t *testing.T) {
	removeScript := createEphemeralTestScript(t, `#!/bin/bash
rm "$1"
`)
	f := filepath.Join(t.TempDir(), "local_file")

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
}

ephemeral "local_command" "remove" {
	command   = "bash"
	arguments = [%[2]q, ephemeral.local_file.file.filename]
}

provider "echo" {
	data = ephemeral.local_command.remove.exit_code
}

resource "echo" "local_file" {}
`, f, removeScript),
				// rm fails if the file is missing, so a zero exit code shows the
				// file existed and was removed before the resource was closed.
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data"), knownvalue.Int64Exact(0)),
				},
			},
		},
	})
}

// Neither the failed open nor any later close may modify or delete whatever
// already exists at the destination.
func TestEphemeralLocalFile_ExistingPathPreserved(t *testing.T) {
	testCases := map[string]struct {
		// create puts something at the destination before Terraform runs.
		create func(t *testing.T, destination string)
		// verify checks that it is still there, unchanged, afterwards.
		verify func(t *testing.T, destination string)
	}{
		"file": {
			create: func(t *testing.T, destination string) {
				if err := os.WriteFile(destination, []byte("pre-existing content"), 0600); err != nil {
					t.Fatal(err)
				}
			},
			verify: func(t *testing.T, destination string) {
				got, err := os.ReadFile(destination)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != "pre-existing content" {
					t.Errorf("existing file was modified, got content: %q", got)
				}
			},
		},
		// Writing through a symlink would create or overwrite a file outside
		// the destination path.
		"dangling symlink": {
			create: func(t *testing.T, destination string) {
				if err := os.Symlink(destination+"_target", destination); err != nil {
					if runtime.GOOS == "windows" {
						t.Skipf("creating symlinks requires extra privileges on Windows: %s", err)
					}
					t.Fatal(err)
				}
			},
			verify: func(t *testing.T, destination string) {
				info, err := os.Lstat(destination)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("existing symlink was replaced, got mode: %s", info.Mode())
				}
				if _, err := os.Lstat(destination + "_target"); !os.IsNotExist(err) {
					t.Errorf("symlink target was created, got error: %v", err)
				}
			},
		},
		"directory": {
			create: func(t *testing.T, destination string) {
				if err := os.Mkdir(destination, 0700); err != nil {
					t.Fatal(err)
				}
			},
			verify: func(t *testing.T, destination string) {
				info, err := os.Lstat(destination)
				if err != nil {
					t.Fatal(err)
				}
				if !info.IsDir() {
					t.Errorf("existing directory was replaced, got mode: %s", info.Mode())
				}
			},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "local_file")
			testCase.create(t, f)

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config:      testAccConfigEphemeralLocalFileContent("This is some content", f),
						ExpectError: regexp.MustCompile(`Ephemeral local file already exists`),
					},
				},
			})

			testCase.verify(t, f)
		})
	}
}

// Terraform does not close an ephemeral resource that failed to open, so a
// failed open must not leave the file behind. These failures cannot be
// provoked through Terraform, so Open is called directly: without private
// data, the path of the file cannot be recorded for Close to delete.
func TestEphemeralLocalFile_FailedOpenLeavesNoFile(t *testing.T) {
	ctx := context.Background()

	var schemaResp ephemeral.SchemaResponse
	(&localFileEphemeralResource{}).Schema(ctx, ephemeral.SchemaRequest{}, &schemaResp)

	testCases := map[string]struct {
		resultSchema schema.Schema
	}{
		"private data cannot be recorded": {
			resultSchema: schemaResp.Schema,
		},
		"result cannot be set": {
			resultSchema: schema.Schema{},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "local_file")

			objectType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
			if !ok {
				t.Fatal("ephemeral local_file schema is not an object")
			}
			config := map[string]tftypes.Value{}
			for attribute, attributeType := range objectType.AttributeTypes {
				config[attribute] = tftypes.NewValue(attributeType, nil)
			}
			config["filename"] = tftypes.NewValue(tftypes.String, f)
			config["content"] = tftypes.NewValue(tftypes.String, "This is some content")

			req := ephemeral.OpenRequest{
				Config: tfsdk.Config{
					Schema: schemaResp.Schema,
					Raw:    tftypes.NewValue(objectType, config),
				},
			}
			resp := ephemeral.OpenResponse{
				Result: tfsdk.EphemeralResultData{Schema: testCase.resultSchema},
			}

			(&localFileEphemeralResource{}).Open(ctx, req, &resp)

			if !resp.Diagnostics.HasError() {
				t.Error("expected an error diagnostic, got none")
			}
			if _, err := os.Lstat(f); !os.IsNotExist(err) {
				t.Errorf("file was left behind by the failed open, got error: %v", err)
			}
		})
	}
}

func TestEphemeralLocalFile_FilesystemFailureReported(t *testing.T) {
	testCases := map[string]struct {
		// destination prepares the filesystem and returns the filename to use.
		destination func(t *testing.T) string
		expected    *regexp.Regexp
	}{
		"directory cannot be created": {
			destination: func(t *testing.T) string {
				notADirectory := filepath.Join(t.TempDir(), "not_a_directory")
				if err := os.WriteFile(notADirectory, nil, 0600); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(notADirectory, "nested", "local_file")
			},
			expected: regexp.MustCompile(`(?s)Create ephemeral local file error.*creating file directory`),
		},
		"file cannot be written": {
			destination: func(t *testing.T) string {
				if runtime.GOOS == "windows" {
					t.Skip("file permissions are not supported on Windows")
				}
				if os.Geteuid() == 0 {
					t.Skip("root can write to a read-only directory")
				}
				readOnly := t.TempDir()
				if err := os.Chmod(readOnly, 0500); err != nil {
					t.Fatal(err)
				}
				return filepath.Join(readOnly, "local_file")
			},
			expected: regexp.MustCompile(`(?s)Create ephemeral local file error.*writing the file`),
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := testCase.destination(t)

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config:      testAccConfigEphemeralLocalFileContent("This is some content", f),
						ExpectError: testCase.expected,
					},
				},
			})
		})
	}
}

func TestEphemeralLocalFile_MissingDirectoriesCreated(t *testing.T) {
	printFileScript := createPrintFileScript(t)
	f := filepath.Join(t.TempDir(), "missing", "nested", "local_file")

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
}

ephemeral "local_command" "read" {
	command   = "bash"
	arguments = [%[2]q, ephemeral.local_file.file.filename]
}

provider "echo" {
	data = ephemeral.local_command.read.stdout
}

resource "echo" "local_file" {}
`, f, printFileScript),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data"), knownvalue.StringExact("This is some content")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func TestEphemeralLocalFile_DirectoryPermissionApplied(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permissions are not supported on Windows")
	}

	testCases := map[string]struct {
		input    string
		expected os.FileMode
	}{
		"default": {
			input:    "",
			expected: 0700,
		},
		"explicit": {
			input:    `directory_permission = "0750"`,
			expected: 0750,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			outer := filepath.Join(t.TempDir(), "missing")
			inner := filepath.Join(outer, "nested")
			f := filepath.Join(inner, "local_file")

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
	%[2]s
}

provider "echo" {
	data = ephemeral.local_file.file.filename
}

resource "echo" "local_file" {}
`, f, testCase.input),
						// The directories outlive the file, so their modes can be
						// checked once the ephemeral resource is closed.
						Check: r.ComposeTestCheckFunc(
							checkDirectoryMode(outer, testCase.expected),
							checkDirectoryMode(inner, testCase.expected),
						),
					},
				},
			})
		})
	}
}

func TestEphemeralLocalFile_InvalidInputRejected(t *testing.T) {
	missingSource := filepath.Join(t.TempDir(), "source_that_does_not_exist")

	testCases := map[string]struct {
		input    string
		expected *regexp.Regexp
	}{
		"invalid content_base64": {
			input:    `content_base64 = "not base64!"`,
			expected: regexp.MustCompile(`illegal base64 data`),
		},
		"missing source": {
			input:    fmt.Sprintf("source = %q", missingSource),
			expected: regexp.MustCompile(`source_that_does_not_exist`),
		},
		"no content argument": {
			input:    "",
			expected: regexp.MustCompile(`No attribute specified`),
		},
		"two content arguments": {
			input:    "content = \"This is some content\"\n\tcontent_base64 = \"VGhpcyBpcyBzb21lIGJhc2U2NCBjb250ZW50\"",
			expected: regexp.MustCompile(`2 attributes specified`),
		},
		"invalid file_permission": {
			input:    "content = \"This is some content\"\n\tfile_permission = \"9999\"",
			expected: regexp.MustCompile(`bad mode permission`),
		},
		"invalid directory_permission": {
			input:    "content = \"This is some content\"\n\tdirectory_permission = \"9999\"",
			expected: regexp.MustCompile(`bad mode permission`),
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), "local_file")

			r.UnitTest(t, r.TestCase{
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_10_0),
				},
				ProtoV5ProviderFactories: protoV5ProviderFactories(),
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []r.TestStep{
					{
						Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	%[1]s
	filename = %[2]q
}

provider "echo" {
	data = ephemeral.local_file.file.filename
}

resource "echo" "local_file" {}
`, testCase.input, f),
						ExpectError: testCase.expected,
					},
				},
			})

			if _, err := os.Lstat(f); !os.IsNotExist(err) {
				t.Errorf("file was created despite the invalid input, got error: %v", err)
			}
		})
	}
}
