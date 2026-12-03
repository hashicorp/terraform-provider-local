// Copyright IBM Corp. 2017, 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/echoprovider"
	r "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestEphemeralLocalFile_Basic_SourceContent(t *testing.T) {
	sourceDirPath := t.TempDir()
	sourceFilePath := filepath.Join(sourceDirPath, "source_file")
	sourceFilePath = strings.ReplaceAll(sourceFilePath, `\`, `\\`)
	// create a local file that will be used as the "source" file
	if err := createSourceFile(sourceFilePath, "local file content"); err != nil {
		t.Fatal(err)
	}

	destinationDirPath := t.TempDir()
	destinationFilePath := filepath.Join(destinationDirPath, "new_file")
	destinationFilePath = strings.ReplaceAll(destinationFilePath, `\`, `\\`)

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: testAccConfigEphemeralLocalSourceFile(sourceFilePath, destinationFilePath),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("source"), knownvalue.StringExact(sourceFilePath)),
					// statecheck.ExpectKnownOutputValue("local_file", knownvalue.StringExact("local file content")),
				},
				Check: checkFileDeleted(destinationFilePath),
			},
		},
		CheckDestroy: checkFileDeleted(destinationFilePath),
	})
}

func TestEphemeralLocalFile_Basic_FileContent(t *testing.T) {
	f := filepath.Join(t.TempDir(), "local_file")
	f = strings.ReplaceAll(f, `\`, `\\`)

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
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("content"), knownvalue.StringExact("This is some content")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func TestEphemeralLocalFile_Basic_EncodedBase64Content(t *testing.T) {
	f := filepath.Join(t.TempDir(), "local_file")
	f = strings.ReplaceAll(f, `\`, `\\`)

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: testAccConfigEphemeralLocalFileEncodedBase64Content("VGhpcyBpcyBzb21lIG1vcmUgY29udGVudAo=", f),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("content_base64"), knownvalue.StringExact("VGhpcyBpcyBzb21lIG1vcmUgY29udGVudAo=")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func TestEphemeralLocalFile_Basic_DecodedBase64Content(t *testing.T) {
	f := filepath.Join(t.TempDir(), "local_file")
	f = strings.ReplaceAll(f, `\`, `\\`)

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []r.TestStep{
			{
				Config: testAccConfigEphemeralLocalFileDecodedBase64Content("This is some base64 content", f),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("content_base64"), knownvalue.StringExact("VGhpcyBpcyBzb21lIGJhc2U2NCBjb250ZW50")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func testAccConfigEphemeralLocalSourceFile(source, filename string) string {
	return fmt.Sprintf(`
ephemeral "local_file" "file" {
	source   = %[1]q
	filename = %[2]q
}

provider "echo" {
	data = ephemeral.local_file.file
}

resource "echo" "local_file" {}
`, source, filename)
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

func testAccConfigEphemeralLocalFileEncodedBase64Content(content, filename string) string {
	return fmt.Sprintf(`
ephemeral "local_file" "file" {
	content_base64 = %[1]q
	filename       = %[2]q
}

provider "echo" {
	data = ephemeral.local_file.file
}

resource "echo" "local_file" {}
`, content, filename)
}

func testAccConfigEphemeralLocalFileDecodedBase64Content(content, filename string) string {
	return fmt.Sprintf(`
ephemeral "local_file" "file" {
	content_base64 = base64encode(%[1]q)
	filename       = %[2]q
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

func TestEphemeralLocalFile_ContentWrittenWhileOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test uses cat and find, which are not available on Windows")
	}

	f := filepath.Join(t.TempDir(), "local_file")

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"echo": echoprovider.NewProviderServer(),
		},
		Steps: []r.TestStep{
			{
				Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content  = "This is some content"
	filename = %[1]q
}

ephemeral "local_command" "read" {
	command   = "cat"
	arguments = [ephemeral.local_file.file.filename]
}

# find prints the path only if the mode is exactly 0700.
ephemeral "local_command" "perm" {
	command   = "find"
	arguments = [ephemeral.local_file.file.filename, "-perm", "700"]
}

provider "echo" {
	data = {
		stdout               = ephemeral.local_command.read.stdout
		perm                 = trimspace(ephemeral.local_command.perm.stdout)
		file_permission      = ephemeral.local_file.file.file_permission
		directory_permission = ephemeral.local_file.file.directory_permission
	}
}

resource "echo" "local_file" {}
`, f),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("stdout"), knownvalue.StringExact("This is some content")),
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("file_permission"), knownvalue.StringExact("0700")),
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("perm"), knownvalue.StringExact(f)),
					// The parent directory already exists, but the default is still reported.
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("directory_permission"), knownvalue.StringExact("0700")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}

func TestEphemeralLocalFile_PermissionsAppliedToExistingFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permissions are not supported on Windows")
	}

	f := filepath.Join(t.TempDir(), "local_file")
	if err := os.WriteFile(f, []byte("pre-existing content"), 0644); err != nil {
		t.Fatal(err)
	}
	// os.WriteFile does not change the mode of an existing file, so make sure
	// the starting mode is what we expect regardless of umask.
	if err := os.Chmod(f, 0644); err != nil {
		t.Fatal(err)
	}

	r.UnitTest(t, r.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(),
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
			"echo": echoprovider.NewProviderServer(),
		},
		Steps: []r.TestStep{
			{
				// find prints the path only if the mode is exactly 0600.
				Config: fmt.Sprintf(`
ephemeral "local_file" "file" {
	content         = "secret content"
	filename        = %[1]q
	file_permission = "0600"
}

ephemeral "local_command" "perm" {
	command   = "find"
	arguments = [ephemeral.local_file.file.filename, "-perm", "600"]
}

ephemeral "local_command" "read" {
	command   = "cat"
	arguments = [ephemeral.local_file.file.filename]
}

provider "echo" {
	data = {
		perm   = trimspace(ephemeral.local_command.perm.stdout)
		stdout = ephemeral.local_command.read.stdout
	}
}

resource "echo" "local_file" {}
`, f),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("perm"), knownvalue.StringExact(f)),
					statecheck.ExpectKnownValue("echo.local_file", tfjsonpath.New("data").AtMapKey("stdout"), knownvalue.StringExact("secret content")),
				},
				Check: checkFileDeleted(f),
			},
		},
		CheckDestroy: checkFileDeleted(f),
	})
}
