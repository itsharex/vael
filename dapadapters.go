package main

// The debug adapters the editor brings itself, as the plugins bring theirs: what
// they debug, how they start, how their tool is installed, and the launch.json
// configurations they offer.

// debugAdapters are the adapters Vael brings.
var debugAdapters = []dapAdapter{
	{
		Language: "go", Type: "go", Name: "Go (Delve)", Command: "dlv",
		Args: []string{"dap", "--listen=127.0.0.1:%d"},
		Install: &dapInstall{
			Label:   "go install github.com/go-delve/delve/cmd/dlv@latest",
			Command: "go install github.com/go-delve/delve/cmd/dlv@latest",
		},
		Configurations: []map[string]any{
			{"name": "当前包", "request": "launch", "mode": "debug", "program": "${workspaceFolder}"},
			{"name": "调试测试", "request": "launch", "mode": "test", "program": "${fileDirname}"},
		},
		builtin: true,
	},
}
