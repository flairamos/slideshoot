// SlideShoot - a Snipaste-style screenshot tool for Windows, written in pure
// Go on top of the Win32 API.
package main

import (
	"fmt"
	"os"
	"strings"

	"slideshoot/internal/app"
	"slideshoot/internal/win"
)

func main() {
	win.SetConsoleOutputCP(65001)
	for _, a := range os.Args[1:] {
		switch strings.ToLower(a) {
		case "--selftest", "-selftest":
			os.Exit(app.SelfTest())
		case "--uitest", "-uitest":
			os.Exit(app.UITest())
		case "--help", "-h", "/?":
			fmt.Print(usage)
			return
		}
	}
	os.Exit(app.Main())
}

const usage = `SlideShoot - 截图 / 贴图 / 滚动截图 / GIF 录制

用法:
  SlideShoot.exe               启动（驻留托盘）
  SlideShoot.exe --selftest    运行自检（截屏、拼接、GIF 编码、标注渲染）
  SlideShoot.exe --help        显示帮助

热键（可在 %APPDATA%\SlideShoot\config.json 中修改）:
  F1            截图
  F3            贴图（粘贴剪贴板图片）
  Shift+F1      滚动截图
  Shift+F2      录制 GIF

截图界面:
  拖拽选择区域        单击直接选中窗口
  Enter / 双击        复制并退出
  Ctrl+S 保存         Ctrl+Z 撤销
  Ctrl+A 全屏         C 复制光标颜色
  Esc 取消工具/退出   [ ] 或滚轮 调整线宽

贴图窗口:
  拖拽移动    滚轮缩放    Ctrl+滚轮透明度
  右键菜单    双击关闭    支持鼠标穿透（托盘菜单可恢复）
`
