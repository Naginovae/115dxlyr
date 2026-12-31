//go:build !windows

package main

import "fmt"

func openPage(string) error {
	return fmt.Errorf("请使用 -open=false 启动，并在浏览器中打开 run.json 内的本地地址")
}
func showError(string) {}

func chooseServerFolder() (string, error) { return "", errNoLauncher }

func localServerRunning(string) (bool, error) { return false, nil }
func matchesDesktopProcess(int, string) bool  { return false }
