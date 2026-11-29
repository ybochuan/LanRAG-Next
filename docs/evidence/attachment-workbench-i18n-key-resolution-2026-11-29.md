# AttachmentWorkbench i18n 键解析修复与上线记录（2026-11-29）

## 问题与根因
用户截图显示按钮直接渲染 `workbench.attachmentWorkbench.actions.extract/upload/link/refresh` 等原始键。不是语言选择错误，也不是缺翻译：
- `frontend/src/i18n/locales/*.ts` 中 `attachmentWorkbench` 块使用扁平点号键，例如 `"actions.extract": "提取附件"`（zh-CN 原 10243 行）。
- `frontend/src/views/lifecycle/AttachmentWorkbench.vue` 调用 `$t('workbench.attachmentWorkbench.actions.extract')`（6–10、42–46、128 行等，共 103 处调用）。
- `frontend/src/i18n/index.ts:26` 的 `createI18n` 未启用 `flatJson`；vue-i18n ^11.4.2 将点号解析为嵌套路径，找不到嵌套对象时回退为键文本。
- `localeKeyAudit.test.ts` 只校验六语键集一致，因此此前未发现路径解析失败。

## 修改
用 `tmp/fix-attachment-workbench-i18n.py` 将六个 locale 的 `attachmentWorkbench` 块统一转换为嵌套对象：
- 收集扁平点号键与已有嵌套 `tags`/`labels`/`reference` 子键，按首次出现顺序去重；
- 保留原始值文本、顶层标量 `title`/`empty`/`importDone`；
- 生成 `actions`/`tags`/`labels`/`dialogs`/`mappings`/`states`/`parse`/`preview`/`extraction`/`importErrors`/`reclaimErrors`/`reclaim`/`relationTypes`/`reference`/`messages` 共 15 个嵌套组。
未启用全局 `flatJson`，未改组件调用点，未改核心 `internal/`。

## 验证命令与退出状态
| 命令 | 退出码 | 结果 |
|---|---:|---|
| `python tmp/fix-attachment-workbench-i18n.py`（LF 修复后重跑） | 0 | 六个 locale 均转换：113 个叶子、15 个组、119 行输入、143 行输出；diff 仅 780+/636- |
| `npm run check-i18n`（frontend） | 0 | 六语键集一致，引用键存在 |
| `npm test`（frontend，PATH 加入 Git usr/bin） | 0 | 全部通过 |
| `npm run type-check`（frontend） | 0 | vue-tsc 通过 |
| `npm run build`（frontend） | 0 | Vite 构建成功 |
| `npx tsx verify-attachment-i18n.ts`（临时文件，已删除） | 0 | 108 个 `workbench.attachmentWorkbench.*` 调用键在六语中全部解析，失败 0；zh-CN 四个按钮分别为“提取附件/上传附件/关联已有文件/刷新” |
| `git diff --check` | 见下方最终核对 | — |

## 部署与产物核对
- `tmp/deploy-web-i18n-fix.sh` 退出 0：将 `frontend/dist` 同步到 `D:/LanRAG-Next/web`，并恢复原 `web/config.js`。
- `web/index.html` 与 `frontend/dist/index.html` SHA-256 均为 `e712e3f83004230b4d566b7c53896e8f53040e18f39544fdc981ace16d22584e`。
- `web/assets/tdesign-icon-offline-DL8dndFS.js` 与构建产物 SHA-256 均为 `58c0f73b1af529c3e84f2b816a4d2931d910634c81dec1cc7f08f87303d6cdf4`。
- 注意：首次转换脚本使用 Python 默认换行写出，导致六个 locale 文件整文件 LF→CRLF；已从 HEAD 恢复并用 `newline='\n'` 重跑转换，最终六个文件 diff 仅约 236 行/文件。
- `web/config.js` 保留，SHA-256 `41bcd7dbc314a4c2282daecc9ba928c0689e40fdd3c059d6e552d6386dd8d797`。

## 未验证 / 边界
- 本轮只按要求部署到 `WEKNORA_WEB_DIR`（`D:/LanRAG-Next/web`）；已安装桌面端 `D:/LanRAG Lite/resources/web` 未刷新，若截图来自桌面端需另行同步并重启。
- 浏览器硬刷新后的页面观感需用户在登录会话中确认；本轮用运行时键解析脚本替代了无法登录的浏览器验证。
- 未重新生成 NSIS 安装包；既有 P5-5 安装包仍含旧 locale。
