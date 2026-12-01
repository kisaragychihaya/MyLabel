# AGENTS.md — MyLabel

图像标注桌面软件（PoC 已完成，进入正式开发阶段）。技术路线：**mygo 原生 UI**（`ui` 包，纯 Go immediate-mode，GPU 渲染，无 WebView、无前端、无 Bun）。

## 技术栈与版本

- Go 1.27.2+，`github.com/egoist/mygo` **锁定 v0.10.0**（pre-1.0 框架，升级作为独立任务评估，不要盲目 `go get -u`）
- 存储：SQLite 工作库 `<图片根>/mylabel.db`（`internal/store`，`modernc.org/sqlite` 纯 Go 无 cgo，WAL）。遗留 `mylabel.annotations.json` 只作交换格式："导出 JSON"按钮 + 打开目录时一次性自动迁移（不删旧文件）
- 图片导入：`internal/imaging`（递归扫描 → JPEG EXIF 物理转正 → 尺寸 → sha256）；尺寸探测用 `image.DecodeConfig`（已注册 jpeg/png/gif + `golang.org/x/image` webp/bmp）
- mygo 框架源码与中文文档：`C:\Users\admin\go\pkg\mod\github.com\egoist\mygo@v0.10.0`（`docs-zh/ui/*.md`、`examples/`）——遇到 API 问题先查这里，不要猜

## 常用命令

```bash
go tool mygo dev          # 开发（热重启，不需 Bun）
go build ./...            # 编译
go vet ./...              # 静态检查
go tool mygo vet ./...    # mygo immediate-mode 误用检查（必须过）
go test ./... -count=1    # 全部测试（必须全绿）
go tool mygo i18n check   # 消息目录检查（必须零 error，目标零 warning）
go test -bench=Benchmark -run='^$' ./internal/app/   # 绘制性能
GOFLAGS="-tags=mygo_nowebview" go tool mygo build    # 出 Windows exe + NSIS 安装包 → dist/windows-amd64/
go tool mygo build -platform web                     # WASM 浏览器版 → dist/web/
go run ./cmd/genimg -dir ./testdata/imgs -n 500      # 生成测试图片（-big 出 8192/10000 大图）
```

产物 `dist/`、测试数据 `testdata/` 不入库。

## 代码结构

```
main.go                 入口：WhenReady + NewWindow(Content: ui.View(a.View)) + OnClose(关闭守卫) + App.Run()
internal/app/           全部应用代码（单包）
  app.go                App 状态结构 + 主视图装配（工具栏/画布+类别面板/缩略图条/状态栏；未打开目录时整页换成 welcome.go 的导航页，工具栏与状态栏都不构建——它们的一切内容都作用于已打开文件夹）、openDir（YOLO 子目录上提到数据集根→扫描→入库→迁移→加载）
  model.go              Ann（可旋转矩形，含 Attributes map）/ImageInfo/docFile/交互模式枚举、Category 别名、Ann↔store.AnnRec 转换
  category.go           类别面板 + 12 色色板 Modal + 生成式调色板（黄金角 HSV）/增删改名换色/删除保护（cmdDeleteCategory）；新工作区类别为空，空表时面板显示提示、curCat=-1（clampCurCat）
  status.go             图片状态：Ctrl+D 切换、首次编辑自动 new→labeling、缩略图圆点颜色
  canvas.go             画布：Box + 单 Draw 回调绘制全部标注（禁止一个标注一个 Element）；poly 用 FillPath+StrokePolyline；类别名 chip 画在画布 DIP 层（≤500 条全画，>500 只画选中），尺寸由 canvasView 每帧按类别名测一次缓存进 App（chipBounds 是绘制与命中共用的唯一几何）
  interact.go           HandleInput 交互状态机（rect/poly/obb 创建、移动/resize/旋转、顶点编辑、框选、整组移动、快捷键、双击开属性、chip 命中、右键 z 序菜单；ToolAI 的单击取点走 aitool.go）
  geom.go               纯几何：局部坐标变换、手柄位置、zoomAroundPoint、resizeHandle/rotateTo、annBounds、obbFromPoints
  polygon.go            多边形纯几何：pointInPolygon/nearestEdge/顶点增删/平移（全部返回新切片，不改入参）
  hit.go                命中测试：顶点 > 手柄 > 边 > 内部（poly 用 pointInPolygon），z 序倒序；chipHitAt 只命中画出来的 chip
  undo.go               命令栈（200 条上限）+ cmdCreate/cmdDelete/cmdModify/cmdReorder + 批量 cmdBatchSet/cmdBatchDelete/cmdDeleteCategory（Command.Img 指明所属图片；Ann 含 slice，快照必须 cloneAnn 深拷贝）
  thumbs.go             缩略图 worker 池（4 goroutine + generation 防串代 + win.Update 回主线程；无窗口不启动）
  tiles.go              大图分块（单边 >8000px 触发，tileSize 2048，overview 概览图）、loadImage
  persist.go            save 走 store（只写 dirtyImages 的图 + 类别）、exportJSON、loadDoc、遗留 JSON 迁移
  irconv.go             app↔IR 转换（rect/poly/rotated_bbox、category key 去重、多环与 attributes 有损计数）
  importapply.go        importer.Dataset → store 的应用管线（类别映射 resolveChoices、applyImport、一条批量 cmdImport undo）
  importwizard.go       "导入标注"向导：格式→路径→映射→报告 四页状态机 + Modal UI；无工作区时按来源路径推导图片根并自动 openDir（parse 前完成）；UI 入口只有工作区工具栏（欢迎页无工具栏），无工作区打开仅是代码/测试路径
  exportconv.go         app→IR 装配（会话内存状态为准，不强制先保存）：类别 appCategoriesToIR、标注 annsToIR、File 用 RelPath 同 cleanImportPath 规则、带 store 的 sha256、inferExportTask 按内容推 det/seg/obb
  exportwizard.go       "导出数据集"向导：格式(任务/VOC 选项)→split→BuildPlan dry-run 报告→输出目录 四页 + 逐图 split 调整子对话框（Overrides 最小化）+ 后台 WriteExport 进度/可取消（ctx，win.Update，无窗口内联跑）+ Toast；VOC seg 掩码默认勾选
  openir.go             openDir 时根下 project.json 的直接导入（优先于遗留 JSON，库中已有标注则跳过）
  nav.go                A/D 图片导航（goImage 只设 selImg，加载交给 thumbStrip 调和）+ F 适应窗口（fitWindow 置 fitOnLoad）
  recent.go             最近打开文件夹列表（welcome 页数据源）：openDir 成功路径 rememberRecent（Clean 去重置顶、截断 recentMax=12）、removeRecent；持久化到 mygo.App.Path(PathUserData)/recent.json（App.recentPath 可注入供测试），读写失败全部静默降级
  welcome.go            a.dir=="" 时整页取代「工具栏+工具条+画布+类别面板+缩略图条+状态栏」的启动导航页：全部内容在页面中轴线上（Scroll + 居中列 MaxWidth 1200，hero/小节标题/卡片行均 Justify Center，卡片 Row Wrap 换行成居中行，12 条纵向滚动）：标题/拖入提示/「打开文件夹…」主按钮（与工具栏共用 openDirDialog）+ 最近打开卡片（200×180，2×2 缩略图拼图 + 文件夹名 + 完整路径，整卡点击 = openDir，卡片内「移除」按钮独占点击）；缩略图后台枚举 recentPicsOf（filepath.WalkDir 集满 4 张即停、绝不走 imaging.Scan，用 imaging.IsImagePath 判扩展名）→ ui.DecodeBitmapScaled → win.Update 回填（recentPics 为 nil 兼作"已启动"标志，回填写入前在 Update 里复查 dir 仍在 recent 中）；文件夹已消失 → forgetRecent（removeRecent + 清缓存）+ WelcomeFolderMissing 以 toast 显示（页面无状态栏）
  carry.go              Ctrl+B 沿用上一张标注（carryPrevImage 深拷贝+换 ID+整批选中，cmdCarry 一条 undo）
  toolstrip.go          左侧 Photoshop 式工具条（toolstripWidth 44，7 按钮：指针/抓手/缩放/选框‖创建三件套，检测到 SAM2 时由 stripSpecs 追加第 8 个 AI 按钮）：toolSpecs 一行一工具（新工具加一行即可），图标按钮 + Label/Tooltip，编辑/视图类与创建类之间 Divider
  icons.go              七个手写 24×24 stroke SVG（currentColor，ui.MustParseSVG）+ AI 工具的两个变体（魔棒+火花 / 魔棒+方框，不在 toolSpecs 里）
  aitool.go             SAM2 智能标注：aiClick（单击取前景点，首点触发 aiEncodeAhead 后台预编码）、aiBoxDragged（按下拖过 click/drag 分界即成框提示：覆盖已收集点、按下顺带收集的点 retractAIPoint 收回、松开立即 aiGenerate；角点归一化左上/右下、label 2/3）、aiPrompt（prompt 快照：框 ⇒ 两角 label 2/3，否则全正点）、aiGenerate（编码/推理，win==nil 内联、否则 goroutine 经 win.Update）、aiEncodeAhead/aiEncodeLanded（预编码的在途标志、代号比对、状态栏反馈开始/完成/失败）、aiFinish（代计数比对、embedding 收编/释放）、aiAdoptEmbedding（缓存唯一写入口，预编码与推理共用）、buildAIAnn（mask→Ann 纯函数：最大连通域→BBox 或 TraceContour+Simplify→映射图像像素）、readRGB24；aiPredict / aiEncodeHook 字段是测试注入点
  opendir.go            resolveOpenDir：Ultralytics 布局 X/images/train 或 X/images 自动上提到数据集根 X（需同级 labels/），不递归上提
  attributes.go         标注属性面板：双击单选标注打开，暂存类别+属性键值对，确定一次性提交为一条 undo
  annmenu.go            作用于单条标注的两个菜单（App 字段 catPick/zMenu，按 Image+ID 认人）：双击 chip = 类别单选列表（点一行即应用，一条 cmdModify）；右键标注 = z 序菜单（上移一层/下移一层/移到顶部/移到底部，一条 cmdReorder，到顶/到底的项 Disabled），面板用 ui.Popover + ui.Button
  close.go              ConfirmClose 关闭守卫（保存失败才弹三选；无窗口直接返回 save 结果）
  drop.go               拖文件/文件夹进窗口打开
internal/maskgeom/      mask 几何纯函数：BBox / LargestComponent（4 连通）/ TraceContour（Moore，Jacob 停止准则）/ Simplify（Douglas-Peucker），坐标为 mask 网格像素
internal/sam2/          sam2_ncnn.dll 的纯 Go FFI 客户端（`//go:build windows`，syscall.NewLazyDLL，CGO_ENABLED=0）；types.go 放共用类型、sam2_stub.go（`//go:build !windows`）提供同签名桩（Detect 恒 false），故 `-platform web` 也能编
internal/store/         SQLite 仓储（categories/images/annotations 三表，schema v4 含 attrs，非并发安全，只在主线程用）；标注顺序 = Anns 切片序（= 绘制序），LoadImages 用 ORDER BY rowid 读、ReplaceAnns 按切片序插入，故保存/重开保持顺序（改这两处会破坏 z 序）
internal/imaging/       递归扫描 + JPEG EXIF 物理转正 + 尺寸 + sha256
internal/ir/            IR 交换模型（bbox/polygon(rings)/rotated_bbox + attributes）、Validate/Normalize、project.json + ir/*.json 读写
internal/importer/      YOLO（det/seg/obb 按字段数+Task 裁决；接受数据集根目录，labels↔images 镜像匹配，data.yaml 或唯一 *.yaml 取类名）/VOC（robndbox 优先、1-based 选项）/COCO（segmentation 联合类型、RLE 两种 counts 降级 bbox）→ IR
internal/exporter/      IR → YOLO/COCO/VOC 数据集目录：BuildPlan（纯计算 dry-run，Report 含 Lossy 规则计数+示例）→ WriteExport（ctx 可取消，临时目录组装→原子改名，已存在目录报错不覆盖，progress 回调）；SplitPolicy.Overrides 逐图强制 train/val；raster.go VOC seg 掩码（Options.VOCSeg：SegmentationClass/Object 调色板 PNG，scanline even-odd 栅格化）
internal/app/visual_test.go  tt.Image() 像素级视觉回归六场景（颜色拟合断言，避开字形区）
locales/                i18n 消息目录：zh-Hans.json（源）+ en.json + catalog_gen.go（`go tool mygo generate` 产物，入库；改文案 = 改 JSON + regenerate）
cmd/genimg/             测试图片生成器
docs/poc-design.md      PoC 架构设计文档
docs/phase1-design.md   阶段 1（数据层）契约
docs/phase2-design.md   阶段 2（seg/多选/类别面板/状态标记）契约
docs/phase3-design.md   阶段 3（IR/导入器/属性/obb 四点）契约
docs/phase4-design.md   阶段 4（exporter 三格式 + 导出向导）契约
docs/phase5-design.md   阶段 5（导航/沿用/视觉回归/导出三遗留/i18n）契约
docs/phase7-design.md   阶段 7（SAM2 智能标注辅助）契约
开发计划书.md           总体开发计划与进度追踪
```

## 铁律（违反会被 QC 打回，`mygo vet` 能发现一部分）

1. `ui.Element` **只在一次构建内有效**：不得存入结构体字段、包变量、goroutine。持久身份用 `ui.Handle`，跨帧状态放 App 字段。
2. 后台 goroutine 改状态必须 `win.Update(func(){...})`；只重绘用 `win.Invalidate()`。
3. `Hovered()` / `PointerPosition()` 只允许在 `Draw` 回调里读。
4. GridView/List 行滚出视口会被回收，缓存（如缩略图）放 App 状态，不放行元素。
5. 标注渲染永远在一个 `Box` 的 `Draw` 回调里循环，**禁止一个标注一个 Element**（帧开销随元素数线性增长）。
6. 同一父元素下 Key 不得重复（严格模式 panic）。
7. 不要新增第三方依赖而不先讨论；不要动 go.mod 的 mygo 版本。

## 坐标系（改画布代码前必读）

- **世界坐标 = 图像绝对像素**；屏幕坐标 = canvas 元素本地 DIP。IR/持久化只存图像像素。
- 指针 → 图像：`HandleInput` 交付的 `ev.X/Y` **已是元素本地 DIP**（不要再用 WindowToLocal，会重复减原点）；`imgPt = (ev - pan) / zoom`。
- 图像 → 屏幕：`screen = pan + img * zoom`。
- 图像层绘制用 `ui.Scaling(z).Then(ui.Translation(pan+origin))`；标注/手柄层在画布局部 DIP 下用**预旋转顶点**（`corners()`）+ `StrokePolyline`——不要用旋转变换的 rect op（CPU 光栅下慢约 20 倍）。
- 缩放任一锚点用 `zoomAroundPoint`（纯函数，光标下图像点不动）；产品决策：Ctrl+滚轮以**图片中心**为锚点。
- 中键 = Button 2；滚轮向用户一格 DY=+99（Windows 语义，平移用 `pan -= D`）。

## 交互约定（labelme 风格，改动需保持）

左侧工具条（Photoshop 式，单一激活工具，启动默认指针）：指针 (V) = 全部编辑交互（单击选中/拖动/手柄 resize/旋转/顶点编辑/双击开属性面板；悬停或拖拽 resize 手柄/边缘时画布光标变为对应方向的系统双向箭头，旋转的标注按手柄拖拽方向吸附到最近的 45°，旋转手柄与多边形顶点不变、Space 平移优先）、抓手 (H) = 左键任意处平移不选中、缩放 (Z) = 方向由工具条缩放图标/再按 Z 切换（chooseTool，图标 +/− 随动），画布单击按当前方向锚点缩放（1.25×/0.8×，不翻转状态；Alt 瞬时反向不改状态；切入工具重置为放大；位移超阈值视为误拖不缩放）、选框 (M) = 左键拖拽框选（起点在标注上也进 marquee，原位单击清空选择）、矩形 (R)/多边形 (P)/旋转框 (O) = 纯创建工具（点击任何位置——包括已有标注上——都直接新建，不做选中/编辑；新建后不再自动选中）、智能标注 (S) = SAM2 点选工具，第 8 个按钮常驻（运行时缺失时点击弹模型下载同意框，见「已知限制」）：未激活 → 激活，已激活 → 多边形 ⇄ 矩形切换（图标与 Tooltip 随动），画布单击追加一个前景点（画布上画十字），按住拖拽（位移超过 click/drag 分界）则进入框提示模式——拖出橡皮筋框、松开即以框为 prompt 立即推理（框覆盖已收集点，按下顺带收集的那一点被收回、undo 栈不留痕，任意方向拖拽归一化为左上/右下两角按 SAM2 label 2/3 发出；分界以内仍算单击），首次单击即在后台预编码当前图（状态栏提示开始/完成/失败，失败不打扰操作、下次首点重试，全局同时只允许一个在途），双击以已收集点为 prompt 跑推理、生成一条 cmdCreate 标注（第二击不新增点，只把最后一点移到指针处），Esc 先取消进行中的框拖拽（按下的点一并收回）再清点并丢弃在途结果（放弃的点同时从撤销/重做栈收回，等于没点过），切工具/切图/openDir 清点（切图与开目录还释放缓存的 embedding）；点收集与生成清点是撤销命令（undo.go 的 cmdAIAddPoint/cmdAIClearPoints）：撤销生成先恢复所有坐标点、再移除标注、再逐个删点，重做反向重放，空类别表同样被拦截；切到创建工具时清空选择（手柄不画、Delete/数字键自然无效），指针↔选框间切换保留选择；切工具丢弃进行中草稿/橡皮筋，拖动手势中不切；Space+左键拖拽 = 抓手平移（任意工具下）；滚轮 = 垂直平移；Shift+滚轮 = 水平平移；Ctrl+滚轮 = 缩放；中键拖拽 = 平移；Shift+空白拖拽 = 框选（任意工具下）；空类别表下三种创建工具都不开草稿，提示「请先在右侧面板添加类别」；chip 单选/双击类别列表与右键 z 序菜单在七个工具下都可用（双击标注本体开属性面板仅指针工具）；旋转框 = 点 4 个角成框（第 4 点即成，Esc 取消、Backspace 删点）；多边形：单击加点、点首顶点/回车/双击闭合（≥3 点）、Esc 取消、Backspace 删末点、拖顶点编辑、Ctrl+点删顶点、双击边插顶点、拖内部整体移动；双击单选标注（rect 任意处、poly 内部）= 属性面板；类别名 chip = 独立控件，优先于其下标注的一切（单选 = 选中该条、双击 = 类别单选列表弹窗，点一行立即改类别并关闭，Esc/取消不改；标签隐藏或 >500 条未选中时不参与命中）；右键标注 = z 序菜单（上移一层/下移一层/移到顶部/移到底部 各一条 undo，已到顶/到底的项置灰；手势或草稿进行中右键无反应，点空白处不弹，点外面/Esc 关闭且不选中、不建草稿）；Ctrl+点击 = 多选切换；Shift+空白拖拽 = 框选；Ctrl+A = 全选；Delete/1-9 作用于全部选中（各一条批量 undo）；拖任一选中项 = 整组平移；resize/旋转/顶点编辑仅单选可用；Esc = 先取消手势再清空选择；Ctrl+D = 标记当前图 done/new；Ctrl+S/Z/Shift+Z = 保存/撤销/重做；A/D = 上一张/下一张（无修饰键才生效，越界不循环只在状态栏提示；拖动手势中拒绝）；Ctrl+B = 沿用上一张标注（深拷贝追加+整批选中，一条 undo）；F = 重新适应窗口居中（无修饰键）；L 或工具栏「标签」= 显示/隐藏类别名 chip（默认显示）。加载图片后自动"适应窗口居中"并把键盘焦点移到画布。

## 测试约定

- `ui.Tester` 有线程泄漏（mygo issue #1902）：**一个测试函数只建一个 Tester，禁止 time.Sleep，动画用 `tt.Advance`**。
- 建 Tester 的 App 若打开了目录（`openDir`），用 `t.Cleanup(a.Close)` 释放 SQLite，否则 Windows 上 `t.TempDir` 清理会因句柄未释放失败。
- 关闭守卫用无窗口路径测（`App.win == nil` 时 `ConfirmClose` 不弹窗，直接返回 `save() == nil`）。
- 坐标/绘制正确性用像素级断言（`tt.Image()` + 标记图），几何纯函数用往返误差断言（<1e-9）。
-  Tester 的滚轮/按键不带修饰键：测 Ctrl/Shift 组合时直接调 `handleCanvasInput` 构造 `ui.InputEvent`。
- Tester 的连击计数是**包内共享、跨测试保留**的（同一个 Tester 复用，时钟只有 `tt.Advance` 才走）：测试开头先 `tt.Advance` 断开上一次的点击序列，否则第一次点击会带着 Clicks=2 进来（会被当成双击）。
- 修改交互行为必须同步更新对应回归测试（见 `interact_test.go` 命名风格 `TestXxxYyy`）。
- 文案断言：`internal/app` 的 `TestMain` 钉死 `MYGO_LOCALE=zh-Hans`（该包有大量中文精确断言）；断言文案时优先查 `locales.*` 表而非硬编码（见 `main_test.go`）；`MYGO_LOCALE=en go test ./...` 必须也能全绿。
- `internal/app` 与根包的 `TestMain` 都把 `mygo.App.SetPath(mygo.PathUserData, ...)` 重定向到临时目录：`New()` 会经 recent.go 读 recent.json、`openDir` 会写它，不重定向会污染真实用户目录并跨测试泄漏。welcome/recent 测试另用 `isolateRecent`（`a.recent = nil` + `a.recentPath` 指向 t.TempDir）逐测试隔离。
- AI 工具（`aitool_test.go`）不依赖真实 DLL、不用 `time.Sleep`：`a.sam = sam2.New(sam2.Config{...})`（`sam2.New` 不加载任何东西）即可让第 8 个按钮出现，`a.aiPredict` 注入合成 mask、`a.aiEncodeHook` 注入预编码结果；无窗口时 `aiGenerate`/`aiEncodeAhead` 都内联跑完，只有过期结果才直接调 `aiFinish` / `aiEncodeLanded` 模拟「goroutine 晚回来」。零值 `sam2.Embedding` 的 `Release` 是 no-op，钩子返回它即可。

- 视觉回归（`visual_test.go`）断颜色不断字形：像素按"目标色 at 覆盖率 over 底色"拟合（容差 ±2），采样避开文字区；画布尺寸有守卫，场景坐标失效会报"装不下测试图片"而非假绿。

## 已知限制（PoC 遗留，见开发计划书 §6 阶段 0 记录）

- 类别数量不限（面板可增删改名换色），且**新工作区不预置任何类别**（cat1..cat9 只是测试 fixture）：空表是合法状态，此时三种创建工具被拦截并提示「请先在右侧面板添加类别」，数字键无动作；`defaultCategoryList()` 仅供测试注入。`images.status` 只有 new/labeling/done 在 UI 里可达，reviewed/skipped 仅保留枚举
- 类别颜色只能从 12 个预设里选（无自由取色器）；`exportJSON` 的 PoC 格式只写类别名，颜色只在工作库里
- 分块大图整图常驻内存（未做按视野懒加载）
- 标注属性是自由文本键值对（schema v4 的 `annotations.attrs`）：没有类型、没有枚举、没有按属性筛选；改类别与改属性经属性面板一次性提交为一条 undo，面板里的类别选择在"确定"前不落库
- 目录扫描已递归（`imaging.Scan`），但无文件监视；`exportJSON` 仍用 Remove+Rename（Windows 无原子覆盖，PoC 接受）
- 遗留 JSON 只在"库中所有图片都没有标注"时自动迁移一次，且不删旧文件；匹配按裸文件名或唯一 base 名；PoC 文档的 ann ID 跨会话复用，导入时按图去重（`ensureUniqueAnnIDs`），加载后 `seedAnnIDCounter` 防止新 ID 撞车
- 缩放工具只有单击/Alt+单击（无 scrubby-drag 与框选放大）；工具条不可自定义
- 5000+ 标注时 CPU 光栅掩码图集是瓶颈（真机 GPU 无此问题）
- UI 文案走 `locales/` 消息目录（zh-Hans 源 + en）；store/importer/exporter/ir/imaging 的 error 字符串保持中文（经 err.Error() 进 UI），属刻意范围外
- 智能标注的 AI 按钮**常驻**工具条（第 8 个按钮，任何机器都在，未就绪仅不可激活）；运行时需要 exe 旁完整布局（`sam2_ncnn.dll` + `models/` 下任意 `sam2*-(encoder|decoder)_fixed.ncnn.param`（如 `sam2-small-`、`sam2.1-tiny-` 前缀，Detect 按排序取第一个）及其 `.bin` + decoder 同级的 `sam2_prompt.bin`；或有 `SAM2_DLL`/`SAM2_ENCODER`/`SAM2_DECODER`/`SAM2_MODEL_DIR` 环境变量）；非 Windows 走 `internal/sam2` 的桩、按钮在但不可用；**获取运行时的交互**：缺 DLL 时启动后台静默补（`internal/sam2/EnsureDLL`，fire-and-forget goroutine 不碰 App 状态）；缺模型时点击 AI 按钮弹同意框（约 106MB、可取消）→ 同意后进度弹窗（文件名+百分比+n/5，Esc/遮罩/取消按钮中断，ctx 断流 + 唯一临时文件名防误删，断点续下），完成后客户端创建、按钮转为可激活（`internal/app/aidl.go` 状态机 none/ask/model + generation 防过期结果）；测试/CI 用 `MYLABEL_NO_SAM_BOOTSTRAP=1` 挡启动的 DLL 自动下载（`internal/app` TestMain 已设），模型下载器经 `App.aiDownloadModel` 注入假实现；**NSIS 安装包经 GitHub Action 构建**（`.github/workflows/release.yml`：runner 下载 Gitee zip → DLL 放 `resources/windows/` → `go tool mygo build`，模型不进安装包）；**后端组合由 DLL 定死**：encoder/decoder 均随构建走（Vulkan 版 DLL 即全 GPU；原有两点 prompt 出空 mask 的 ncnn Vulkan bug 已在 libsam2_ncnn v0.2.2 修复，CPU decode 约 75ms、Vulkan decode 约 24ms）——任意点数都正确（探针矩阵验证），无需任何环境变量；提示词支持正点（单击）与框（按下拖拽、松开即跑、覆盖已收集点），负点提示与框+点混合 prompt 不做，亦无交互精炼/mask 预览/模型设置界面，embedding 只按「当前图」缓存一份；首个点收集时后台预编码当前图（含 decoder net 预热，状态栏提示开始/完成/失败，失败不打扰操作、下次首点重试，全局同时只允许一个在途），双击通常只剩解码（CPU 约 75ms），但预编码失败、或双击快于一次编码（CPU 约 3.3s）时仍要等编码——那时推理自己再编码一次（多花一次编码时间，不与在途预编码合并等待）
- 万级图片与 >8000px 大图已压测（阶段 5 W5，无窗口 headless 计时）：10000 张 640×480 openDir（扫描+EXIF+sha256+SQLite 同步）≈2.3s，单张 640×480 loadImage ≈2-3ms；8192×8192 分块大图 loadImage ≈1.1s。缩略图条万级滚动的主观流畅度与 GUI 内大图缩放/平移未自动化，需人工抽查
