//go:build !linux && !darwin && !windows

package agent

import (
	"fmt"
	"runtime"
)

func InstallService(ServiceConfig) error {
	return fmt.Errorf("当前系统（%s）暂不支持内置开机自启安装", runtime.GOOS)
}

func UninstallService(string, bool) error {
	return fmt.Errorf("当前系统（%s）暂不支持内置服务卸载", runtime.GOOS)
}

func ServiceStatus(string) error {
	return fmt.Errorf("当前系统（%s）暂不支持内置服务状态查询", runtime.GOOS)
}
