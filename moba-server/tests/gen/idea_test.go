package gen

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"text/template"

	"github.com/2comjie/moba-server/internal/consts"
	"github.com/2comjie/ntool/util"
)

type RunConfig struct {
	Name       string
	ModuleName string
	Args       string
	Package    string
	WorkDir    string
}

// WorkSpace 为 true 时将运行配置写入上一级 workspace 的 .run 目录
var WorkSpace = true

func TestGenerate(t *testing.T) {
	const runTemplate = `<component name="ProjectRunConfigurationManager">
  <configuration default="false" name="{{.Name}}" type="GoApplicationRunConfiguration" factoryName="Go Application">
    <module name="{{.ModuleName}}" />
    <working_directory value="$PROJECT_DIR${{.WorkDir}}" />
    <useCustomBuildTags value="true" />
    <parameters value="{{.Args}}" />
    <kind value="PACKAGE" />
    <package value="{{.Package}}" />
    <directory value="$PROJECT_DIR$" />
    <method v="2" />
  </configuration>
</component>
`

	moduleRoot, modulePath, err := util.GetModuleNameAndModuleRootDir()
	if err != nil {
		t.Fatal(err)
	}
	projectRoot := moduleRoot
	workDir := ""
	if WorkSpace {
		projectRoot = filepath.Dir(moduleRoot)
		workDir = "/" + filepath.Base(moduleRoot)
	}
	savePath := filepath.Join(projectRoot, ".run")
	if err := os.MkdirAll(savePath, 0o755); err != nil {
		t.Fatal(err)
	}

	tpl := template.Must(template.New("run").Parse(runTemplate))
	for index, serviceName := range consts.Services {
		config := RunConfig{
			Name:       fmt.Sprintf("%d_%s", index+1, serviceName),
			ModuleName: filepath.Base(projectRoot),
			Args:       fmt.Sprintf("-Env Local -ServerName %s -ServerIndex 0", serviceName),
			Package:    modulePath + "/App/" + serviceName,
			WorkDir:    workDir,
		}
		var buffer bytes.Buffer
		if err := tpl.Execute(&buffer, config); err != nil {
			t.Fatal(err)
		}
		filePath := filepath.Join(savePath, config.Name+".run.xml")
		if err := os.WriteFile(filePath, buffer.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("已生成 %s", filePath)
	}
}
