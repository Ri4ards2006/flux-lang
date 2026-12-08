[English](README.md) | 简体中文

<div align="center">

<img src="./assets/flux_banner.jpeg" alt="flux-lang Banner" width="100%" />

# ⚡ flux-lang

### *确定性字节码工具链与虚拟执行孤岛*

[![Language: Go 1.22+](https://img.shields.io/badge/Language-Go%201.22%2B-00ADD8?style=for-the-badge&logo=go&logoColor=white)](#-技术栈与工具链流水线)
[![Architecture: 16-Register Bytecode VM](https://img.shields.io/badge/Architecture-16--Register%20Bytecode%20VM-informational?style=for-the-badge&color=8A2BE2)](#-架构设计与-isa-参考)
[![Memory: 1 MB Static Heap | Zero-GC](https://img.shields.io/badge/Memory-1%20MB%20Static%20Heap%20%7C%20Zero--GC-orange?style=for-the-badge)](#3-自定义堆管理器1-mb-静态内存)
[![Dependencies: Pure Stdlib](https://img.shields.io/badge/Dependencies-Pure%20Stdlib-brightgreen?style=for-the-badge)](#-技术栈与工具链流水线)
[![License: ISC](https://img.shields.io/badge/License-ISC-blue?style=for-the-badge)](./LICENSE)
[![Phase 1: 100% Complete](https://img.shields.io/badge/Phase%201-100%25%20Turing--Complete-success?style=for-the-badge)](#-演进路线与里程碑)

</div>

<br>

| <img src="./assets/kuro_mascot.jpeg" width="220" alt="Kuro Mascot" /><br>🦫 **Kuro (知流)**<br>*编译器海狸* | **flux-lang** 是一套完全从零构建、零第三方依赖的确定性系统编译器与寄存器虚拟机，全部使用纯 Go 标准库实现。<br><br>为了彻底规避运行时 GC 停顿（$\Delta t_{\text{GC}} = 0$），**flux-lang** 将可读的系统级汇编源码编译为紧凑的 `.flx` 二进制字节码，并在一块完全自主管理的 **1 MB 静态 RAM 孤岛** 中执行。虚拟机内置 16 个 32 位通用寄存器、条件标志位、子程序调用栈以及 First-Fit 手动堆管理器。 |
| :---: | :--- |

---

## 📜 设计动机与核心理念

在现代工程体系中，层层叠叠的高级抽象、JIT 编译器、运行时垃圾回收器与第三方框架，往往把程序与内存、指令译码器之间的底层机械细节遮蔽得严严实实。

**`flux-lang` 的目标是脱离一切外部依赖与解析器生成器，从第一性原理出发，将编译与执行流水线的每个环节彻底透明化：**

1. **零分配词法扫描（Zero-Allocation Lexer）**：使用单次遍历的字节游标，直接通过源码缓冲区的子切片生成强类型 Token，热路径零堆分配。
2. **递归下降 AST 构建**：手写递归下降解析器，在生成确定性抽象语法树（AST）的同时支持错误累积与诊断信息输出。
3. **两遍式二进制代码生成**：实现字符串常量池去重、前向跳转标签记录以及二次回填（Backpatching），输出扁平的 `.flx` 二进制格式。
4. **虚拟 CPU 派发与调用栈**：指令指针（`PC`）驱动扁平代码段执行，维护条件标志位（`ZeroFlag`、`SignFlag`），并通过 `CallStack` 支持嵌套与递归子程序调用。
5. **确定性静态内存孤岛**：在固定 1 MB 静态数组中实现手动 First-Fit 堆分配器，涵盖 6 字节块头管理、空闲块分裂（Block Splitting）与双重释放（Double-Free）拦截。

归根结底，计算的本质就是**指令派发与内存边界控制**。`flux-lang` 正是对这一理念的极简工程实践。

```text
+-----------------------------------------------------------------------------------------+
|                                 FLUX 编译与执行流水线                                     |
+-----------------------------------------------------------------------------------------+
|  [ 源码文本 (.flx) ]                                                                     |
|         │                                                                               |
|         ▼  (零分配子切片扫描)                                                             |
|  [ Lexer (Token 流) ]                                                                    |
|         │                                                                               |
|         ▼  (递归下降解析与诊断收集)                                                       |
|  [ AST (ast.Program) ]                                                                  |
|         │                                                                               |
|         ▼  (两遍式汇编与标签回填)                                                         |
|  [ 扁平 .flx 二进制文件 ] ── [ 15 字节魔数文件头 + 字符串常量池 + 代码段 ]                   |
|         │                                                                               |
|         ▼  (虚拟 CPU 二进制加载器)                                                        |
|  [ 寄存器 CPU (R1..R16) ] <════> [ 1 MB 静态 RAM 孤岛 (Alloc/Free/Split) ]               |
|         │                                                                               |
|         ▼  (CallStack 与标志位: ZeroFlag, SignFlag, PC)                                  |
|  [ 确定性执行: 循环、子程序、事件回调与硬件引脚模拟 ]                                        |
+-----------------------------------------------------------------------------------------+
```

### 四大核心架构支柱

* **⚡ 执行期零宿主机堆分配**：字节码加载完毕后，VM 仅在 1 MB 静态字节数组（`var RAM [1024*1024]byte`）中操作内存，不触发宿主机内存分配与 GC 抖动（$\Delta t_{\text{GC}} = 0$）。
* **🧩 彻底解耦的双模块结构**：编译器（`flux/compiler`）与虚拟机运行时（`flux/vm`）作为两个完全独立的 Go 模块维护，两者仅通过 `.flx` 二进制协议交互。
* **🛡️ 强化的内存安全不变量**：手动内存管理强制校验指针合法性——越界或未对齐指针返回 `memory: invalid address`，重复释放立即触发 `memory: double free`。
* **🔌 硬件交互与多值逻辑扩展基础**：原生内置 GPIO 引脚触发指令（`OP_TRIGGER_PIN`）与聊天事件钩子（`OP_ON_CHAT`），为实时遥测和后续平衡三进制（Balanced Ternary）扩展预留架构空间。

> [!NOTE]
> *“从零构建一台虚拟机，会让你真正意识到内存并不是无限延伸的云端资源，而是一片由偏移量、块头元数据和对齐边界构成的物理领土。当你亲手掌管每一个字节时，软件才能获得真正的确定性。”*

---

## 🛠 技术栈与工具链流水线

<div align="center">
  <img src="./assets/flux_pipeline.jpeg" alt="flux-lang Toolchain Pipeline" width="100%" />
  <br>
  <sub><b>图 1：</b>从零分配源码解析到寄存器执行与静态内存管理的全链路流水线。</sub>
</div>

<br>

`flux-lang` **零第三方依赖**，仅使用 Go 标准库（`strings`、`bytes`、`encoding/binary`、`bufio`、`os`、`fmt`、`errors`）。国内开发者无需配置 `GOPROXY` 或拉取外部依赖，安装 Go 1.22+ 后即可完全离线编译与运行测试。

| 层级 / 组件 | 目录位置 | 技术实现 | 状态 |
| :--- | :--- | :--- | :---: |
| **Lexer** | `compiler/lexer` | 单遍顺序游标扫描，零堆分配，Token 字面量直接引用源码子切片 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **AST** | `compiler/ast` | `Statement` / `Expression` 节点接口，支持树结构转储与诊断输出 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **Parser** | `compiler/parser` | 递归下降解析器，支持多错误收集与无花括号代码块边界启发式判定 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **Codegen** | `compiler/codegen` | 两遍式二进制代码生成器，支持字符串常量池去重与跳转标签回填 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **Virtual CPU** | `vm/cpu` | 16 个 32 位通用寄存器、条件标志位（`ZF`、`SF`）、调用栈与派发循环 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **Heap Manager** | `vm/memory` | 1 MB 静态 RAM 孤岛，First-Fit 遍历、6 字节块头、块分裂与双重释放检测 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |
| **CLI 工具链** | `compiler/main.go`<br>`vm/main.go` | `flux-compiler` 与 `flux-vm` 命令行工具，支持标准 UNIX 管道与交互式事件模拟器 | ![Complete](https://img.shields.io/badge/Status-Complete-brightgreen?style=flat-square) |

更多内部实现细节请参阅 [ARCHITECTURE.md](./ARCHITECTURE.md) 与 [ROADMAP.md](./ROADMAP.md)。

---

## 📐 架构设计与 ISA 参考

### 1. `.flx` 二进制协议格式

编译产出的 `.flx` 文件由固定的 15 字节文件头、去重后的字符串常量池以及扁平字节码代码段依次组成：

```text
+-----------------------+---------------+-----------------------+-----------------------+-----------------------+
|  Magic "FLUX" (4 B)   | Version (1 B) | ConstantCount (2 B BE)| CodeSectionOff (4 B)  | CodeSectionSize (4 B) |
+-----------------------+---------------+-----------------------+-----------------------+-----------------------+
|  Constant Pool: [ Length: Uint32 BE ][ UTF-8 String Data N Bytes ] ...                                       |
+---------------------------------------------------------------------------------------------------------------+
|  Code Section: [ Raw Instruction Bytecode Stream ... ]                                                        |
+---------------------------------------------------------------------------------------------------------------+
```

### 2. 完整指令集架构（ISA）

虚拟 CPU 逐字节解码单字节操作码，所有多字节立即数与偏移量均采用大端序（Big-Endian）编码：

| Opcode | 助记符 | 编码布局 | 语义与执行行为 |
| :---: | :--- | :--- | :--- |
| `0x01` | `OP_ALLOC` | `[0x01] [Reg:1] [Size:4 BE]` | `Registers[Reg] = Heap.Alloc(Size)` |
| `0x02` | `OP_FREE` | `[0x02] [Reg:1]` | `Heap.Free(Registers[Reg])` |
| `0x03` | `OP_MOV_REG_REG` | `[0x03] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Src]` |
| `0x04` | `OP_MOV_REG_INT` | `[0x04] [Dst:1] [Val:4 BE]` | `Registers[Dst] = Val` |
| `0x05` | `OP_MOV_REG_STR` | `[0x05] [Dst:1] [ConstIdx:4 BE]` | 将常量池字符串拷贝至堆内存，写入指针至 `Registers[Dst]` |
| `0x06` | `OP_TRIGGER_PIN` | `[0x06] [Pin:1] [State:1]` | 模拟切换硬件 GPIO 引脚电平状态 |
| `0x07` | `OP_SEND_CHAT` | `[0x07] [Operand:4 BE]` | 最高位 Bit 31 置 1 表示常量池索引；置 0 表示寄存器中的堆指针 |
| `0x08` | `OP_ON_CHAT` | `[0x08] [TrigIdx:4] [Reg:1] [Start:4] [Len:4]` | 注册事件处理器，并在顺序执行阶段跳过回调体字节 |
| `0x09` | `OP_ADD` | `[0x09] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] + Registers[Src]`（`uint32` 回绕） |
| `0x0A` | `OP_SUB` | `[0x0A] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] - Registers[Src]`（`uint32` 回绕） |
| `0x0B` | `OP_MUL` | `[0x0B] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] * Registers[Src]`（`uint32` 回绕） |
| `0x0C` | `OP_DIV` | `[0x0C] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] / Registers[Src]`（除零立即报错） |
| `0x0D` | `OP_AND` | `[0x0D] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] & Registers[Src]`（按位与） |
| `0x0E` | `OP_OR` | `[0x0E] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] \| Registers[Src]`（按位或） |
| `0x0F` | `OP_XOR` | `[0x0F] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] ^ Registers[Src]`（按位异或） |
| `0x10` | `OP_SHL` | `[0x10] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] << Registers[Src]`（移位量 $\ge 32$ 时归零） |
| `0x11` | `OP_SHR` | `[0x11] [Dst:1] [Src:1]` | `Registers[Dst] = Registers[Dst] >> Registers[Src]`（移位量 $\ge 32$ 时归零） |
| `0x12` | `OP_CMP` | `[0x12] [Reg1:1] [Reg2:1]` | 更新条件标志位：`ZeroFlag = (Reg1 == Reg2)`，`SignFlag = (Reg1 < Reg2)` |
| `0x13` | `OP_JMP` | `[0x13] [TargetPC:4 BE]` | 无条件跳转：`PC = TargetPC` |
| `0x14` | `OP_JZ` | `[0x14] [TargetPC:4 BE]` | 当 `ZeroFlag == true` 时跳转至 `TargetPC`，否则 `PC += 5` |
| `0x15` | `OP_JNZ` | `[0x15] [TargetPC:4 BE]` | 当 `ZeroFlag == false` 时跳转至 `TargetPC`，否则 `PC += 5` |
| `0x16` | `OP_CALL` | `[0x16] [TargetPC:4 BE]` | 将返回地址（`PC + 5`）压入 `CallStack` 并跳转至 `TargetPC` |
| `0x17` | `OP_RET` | `[0x17]` | 从 `CallStack` 弹出返回地址写入 `PC`（空栈触发下溢错误） |

---

### 3. 自定义堆管理器（1 MB 静态内存）

虚拟堆完全运行在一段连续的 1 MB 静态数组内部，不调用任何宿主机内存分配原语：

```text
+-----------------------+------------------+------------------+------------------------------------+
|  BlockSize (4 Bytes)  | IsAlloc (1 Byte) | Padding (1 Byte) |         Data Payload (N Bytes)     |
|   uint32 Big-Endian   | 0 = Free, 1 = Occ|  Alignment Pad   |        用户分配数据区                |
+-----------------------+------------------+------------------+------------------------------------+
```

* **分配策略**：从基址 `0x000000` 起执行 First-Fit 线性遍历。
* **块分裂机制**：当选中空闲块的剩余空间满足 $\text{remainder} \ge 6\text{ 字节}$（块头大小）时，自动切分出新的空闲块头；若不足 6 字节则保留原块大小以维持块链完整性。
* **异常拦截**：
  * 地址越界或小于块头偏移时返回 `memory: invalid address`。
  * 释放已处于空闲状态的内存块时返回 `memory: double free`。
  * 连续可用空间不足时返回 `ErrOOM`（`memory: out of memory`）。

---

## 🚀 快速开始

### 依赖环境

* Go `1.22+`（纯标准库项目，无需联网拉取依赖）

### 1. 将源码编译为 `.flx` 字节码

可以直接通过标准输入管道或文件路径调用编译器 CLI（注意：当前词法分析器暂不支持行内注释）：

```bash
cd compiler

# 编译包含子程序、算术运算、循环与事件钩子的程序
echo '
ALLOC R1, 32
MOV R1, "System Booted"
SEND_CHAT R1
FREE R1

MOV R1, 5
CALL factorial
JMP after_math

factorial:
  MOV R2, 1
  MOV R3, 1
fact_loop:
  CMP R1, R3
  JZ fact_done
  MUL R2, R1
  SUB R1, R3
  JMP fact_loop
fact_done:
  MOV R1, R2
  RET

after_math:
ON_CHAT "!hype", R4
  SEND_CHAT "Hype triggered!"
  TRIGGER_PIN 18, 1
' | go run main.go -o ../vm/program.flx -
```

> 提示：省略 `-o` 参数时，`flux-compiler` 默认输出 Token 流；传入 `-ast` 可打印解析后的抽象语法树。

### 2. 在虚拟机中运行字节码

```bash
cd ../vm

# 在 1 MB 虚拟执行孤岛中运行编译后的字节码
go run main.go program.flx
```

### 3. 交互式聊天事件模拟

如果程序注册了 `ON_CHAT` 监听器，`flux-vm` 在顶层字节码执行完毕后会自动进入交互式事件模拟器。按 `<username>: <message>` 格式输入即可触发对应回调：

```text
SEND_CHAT "System Booted"
ON_CHAT subscribed pattern="!hype" user_var=R4 body=[84..92)
--- interactive chat simulator ---
format: <username>: <message>
Ctrl+D, blank line, or 'quit' to exit
Alice: !hype
>>> ON_CHAT match pattern="!hype" username="Alice" user_var=R4 username_addr=44
SEND_CHAT "Hype triggered!"
TRIGGER_PIN pin=18 state=1
<<< ON_CHAT block end
```

### 4. 运行完整测试套件

分别在编译器与虚拟机模块中执行全部单元测试：

```bash
# 测试编译器（Lexer、Parser、AST、Codegen、CLI）
cd compiler && go test ./... -v -count=1

# 测试虚拟机（Heap Manager、CPU、ALU、条件分支、CallStack）
cd ../vm && go test ./... -v -count=1
```

---

## 🗺 演进路线与里程碑

```text
┌──────────────────────────────────────────────────────────────────────────────────┐
│                             FLUX 演进路线时间轴                                    │
├─────────────────────────┬─────────────────────────┬──────────────────────────────┤
│ Phase 1: 图灵完备核心    │ Phase 2: 三进制逻辑扩展  │ Phase 3: 硬件与网络集成       │
│ [====================]  │ [····················]  │ [····················]       │
│ 已完成 (100%)            │ Q3 / Q4                 │ 规划中                       │
└─────────────────────────┴─────────────────────────┴──────────────────────────────┘
```

- [x] **Phase 1：核心语言与 ALU（图灵完备嵌入式脚本内核）**
  - [x] 16 个 32 位通用寄存器（`R1`–`R16`）。
  - [x] 1 MB 静态 RAM First-Fit 堆管理器（`ALLOC`、`FREE`、块分裂、双重释放保护）。
  - [x] 9 条 3 字节 ALU 指令（`ADD`、`SUB`、`MUL`、`DIV`、`AND`、`OR`、`XOR`、`SHL`、`SHR`）。
  - [x] 条件标志位（`ZeroFlag`、`SignFlag`）与比较指令（`CMP`）。
  - [x] 无条件与条件跳转（`JMP`、`JZ`、`JNZ`）及标签回填。
  - [x] 子程序调用栈（`CALL`、`RET`、`MaxCallStackDepth` 递归深度保护）。
- [ ] **Phase 2：三进制逻辑与多值架构**
  - [ ] 原生 Trit（`-1`、`0`、`+1`）与 9-trit Tryte 数据类型。
  - [ ] Kleene 三值逻辑门（`AND3`、`OR3`、`NOT3`）。
  - [ ] 平衡三进制算术单元。
- [ ] **Phase 3：硬件仿真与网络事件总线**
  - [ ] 实时 Twitch IRC TCP Socket 守护进程。
  - [ ] 实时 I2C / SPI 外设总线模拟。
  - [ ] 面向硬件引脚中断的中断向量表（`IVT`）。
- [ ] **Phase 4：运行时加固与开发工具链**
  - [ ] 独立反汇编器（`flux-disasm`）。
  - [ ] 字节码优化 Pass（常量折叠、死代码消除）。
  - [ ] 交互式单步调试器与终端 TUI 内存观测器。

---

## 📄 开源协议

本项目基于 **ISC License** 开源，完整条款请参阅 [LICENSE](./LICENSE)。

<br>

<div align="center">
  <sub>对确定性系统的极致追求。由 <a href="https://github.com/Ri4ards2006">Richard Zuikov</a> 构建。</sub>
</div>
