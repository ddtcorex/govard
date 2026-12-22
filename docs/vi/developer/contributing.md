---
title: Đóng góp cho Govard
description: Cách thiết lập môi trường phát triển, tuân thủ chuẩn code, và gửi thay đổi cho dự án Govard.
---

# Đóng góp (Contributing)

Tài liệu này hướng dẫn quy trình đóng góp mã nguồn cho dự án Govard.

## Thêm trang tài liệu mới

`sitemap.xml`, canonical link, hreflang và thẻ Open Graph đều được tự động sinh khi build từ `docs/.vitepress/seo.ts` — không bao giờ sửa tay `sitemap.xml`. Mọi trang mới trong `docs/` phải có `title` và `description` riêng trong frontmatter; trang nào thiếu sẽ dùng mô tả chung của site, làm giảm khả năng xếp hạng tìm kiếm.

---

## Yêu cầu về bộ công cụ phát triển (Toolchain Requirements)

| Công cụ | Phiên bản yêu cầu | Lệnh kiểm tra |
| :--- | :--- | :--- |
| Go | `1.27.5+` | `go version` |
| Node.js | `26+` | `node --version` |
| pnpm | `12.x` | `pnpm --version` (chỉ cho desktop) |
| Docker Engine + Compose | Mới nhất | `docker --version` |
| Wails | `v3.1.0`, là Go module: `go tool wails3 version` (chỉ cho desktop) |
| golangci-lint | `v2.15+` | `golangci-lint --version` |

```bash
# Kiểm tra nhanh tất cả công cụ
go version
node --version
go tool wails3 version
docker --version
golangci-lint --version
```

---

## Ghim phiên bản phụ thuộc (Dependency Holds)

Stack Go bám bản stable mới nhất. Hai module nằm dưới bản mới nhất vì upstream
khiến việc nâng cấp bất khả thi, và cả hai được khai báo trong
`internal/depsaudit/holds.json`:

| Module | Ghim tại | Vì sao không dùng được bản mới nhất | Bỏ ghim khi |
| :--- | :--- | :--- | :--- |
| `github.com/gobwas/glob` | `v0.2.3` | `v1.1.0` bỏ hai package `syntax/ast` và `syntax/lexer` mà `goreleaser/fileglob`, đi qua packager của `wails3`, vẫn import; ép lên thì build fail với `no required module provides package github.com/gobwas/glob/syntax/ast` | `goreleaser/fileglob` có bản dùng API glob mới, hoặc `wails3` thôi dùng `nfpm` |
| `github.com/wailsapp/task/v3` | `v3.40.1-patched3` | bản `v3.40.1` khai module path là `github.com/go-task/task/v3` nên không thể require dưới path của fork | wails phát hành lại fork với path khớp, hoặc bỏ nó |

`go run ./scripts/depsaudit` in ra ba nhóm (bị ghim, do module khác quyết định,
có thể nâng) và exit code là hợp đồng: `0` nghĩa là mọi ghim vẫn còn chặn, `1`
nghĩa là một ghim không còn chặn gì (phải đọc lại bảng), `2` nghĩa là không kiểm
chứng được, hoặc vì không tới được module proxy, hoặc vì có module không phân
loại được. Với `2` thì các ghim chưa được đánh giá và không được sửa. Lệnh này
chạy hàng tuần trong workflow bảo mật và chạy tay, song song với đợt grep phiên
bản hàng quý.

Nhóm "do module khác quyết định" được xét với build tag desktop
(`desktop,production`), vì một dependency chỉ được import bởi code desktop không
được phép đọc như module không dùng.

Muốn thử bỏ một ghim, chạy lệnh trong dòng của nó: fail tức là ghim vẫn cần, thành
công tức là bỏ được và nâng lên. Module mà phiên bản do module khác quyết định thì
chỉ được báo cáo, không ghim: `go mod tidy` xoá require không ai import, nên ghim
ở đó chỉ tạo cảm giác được thực thi. Ghim thứ hai thử bằng
`go get github.com/wailsapp/task/v3@v3.40.1`, lỗi trả về là `module declares its
path as: github.com/go-task/task/v3`.

## Bản đồ thư mục mã nguồn (Repository Map)

```
cmd/govard/main.go           Điểm vào của CLI
cmd/govard-desktop/          Điểm vào của Desktop (được build bởi Wails)
desktop/                     Mã nguồn Desktop Wails 3 (Go backend + frontend Vite, island React)
internal/cmd/                Triển khai các lệnh CLI bằng thư viện Cobra
internal/engine/             Logic điều phối container, cấu hình và blueprint
internal/engine/bootstrap/   Các quy trình bootstrap framework
internal/engine/remote/      Các helper quản lý sync/deploy/SSH từ xa
internal/proxy/              Các helper định tuyến và TLS của Caddy proxy
internal/updater/            Logic thông báo và kiểm tra cập nhật phiên bản
internal/ui/                 Các helper kết xuất terminal
tests/cli/                   Các kiểm thử CLI đa package và guard hợp đồng
tests/integration/           Các package kiểm thử tích hợp, harness và fixture theo miền (có tag)
tests/testdata/              Fixture snapshot framework
desktop/frontend/tests/      Bộ kiểm thử Node cho frontend desktop
install.sh                   Script cài đặt hợp nhất
scripts/                     Script hỗ trợ build (macOS pkg, v.v.)
.goreleaser.yml              Cấu hình phát hành release artifact
.github/workflows/           Tự động hóa CI/release/bảo mật trên GitHub
```

---

## Các lệnh biên dịch (Build Commands)

```bash
make build           # Build Govard cho nền tảng hiện tại của bạn
make install         # Build + cài đặt trực tiếp vào hệ thống PATH
make install-release # Cài đặt binary phát hành chính thức

# Lệnh build trực tiếp
go build -o govard cmd/govard/main.go
```

---

## Cắt bản Beta

Bản beta dùng tag dạng `vX.Y.Z-beta.N` (ví dụ `v1.60.0-beta.1`), tag thẳng
từ commit hiện tại — không cần bump version ở `root.go`, `app.go`,
`package.json`, hay thêm entry vào `CHANGELOG.md`. Push tag sẽ
kích hoạt cùng pipeline `.github/workflows/release.yml` như bản stable;
`prerelease: auto` trong `.goreleaser.yml` sẽ đánh dấu GitHub Release đó là
prerelease, nên nó sẽ không xuất hiện qua `GET /releases/latest` và không
tự động đến tay user đang ở channel stable. User chủ động opt-in bằng
`govard self-update --channel beta`.

---

## Các lệnh kiểm thử (Test Commands)

### Các lệnh Makefile khuyên dùng

```bash
make test            # Bộ kiểm thử đầy đủ: lint + fmt-check + vet + frontend + unit + integration
make test-unit       # Chỉ chạy các unit test của Go
make test-integration # Chạy tích hợp kiểm thử (yêu cầu Docker)
make vet             # Chạy go vet
make fmt             # Chạy gofmt ./...
```

### Các lệnh tương đương trên CI (CI-Equivalent)

```bash
make lint            # Chạy golangci-lint (khớp với version trên CI)
make fmt-check       # Kiểm tra xem có file Go nào cần chạy gofmt -s
make vet             # Chạy go vet
make test-unit       # Chạy Go unit tests
make test-frontend   # Chạy các kiểm thử Node.js frontend
make test-integration-ci # Chạy các tích hợp kiểm thử song song (hành vi của CI)
```

### Lệnh chạy trực tiếp

```bash
go test $(go list ./... | grep -v '^govard/tests/integration') -v
go test -p 1 -tags integration ./tests/integration/... -v -timeout 30m
```

---

## Phát triển Desktop (Desktop Development)

Khởi chạy chế độ phát triển Wails dev thông qua CLI wrapper:

```bash
DISPLAY=:1 govard desktop --dev
```

Để kiểm thử giao diện trực tiếp trên trình duyệt, truy cập địa chỉ:

```
http://localhost:34115
```

Đường dẫn này sẽ kết nối trực tiếp với Go backend thực tế để tải dữ liệu dự án thật.

---

## Cấu trúc và Quy ước kiểm thử (Test Layout & Conventions)

Mỗi kiểm thử mới đặt đúng chỗ bảng dưới đây quy định. Khối unit test gom chung trong `tests/` đã bị bỏ và không được đưa lại: `tests/` chỉ chứa những gì không thuộc riêng một package nào.

| Kiểm thử hoặc helper | Đặt ở đâu |
| :--- | :--- |
| Unit test của một package | `internal/<pkg>/*_test.go`, dạng `package <pkg>_test` (hoặc `package <pkg>` khi cần mã unexported và không tạo import cycle) |
| Truy cập mã unexported chỉ cho kiểm thử | `internal/<pkg>/export_test.go` (`package <pkg>`, không bao giờ vào bản build) |
| Kiểm thử CLI black-box đa package, guard của repo | `tests/cli/` (`package clitests`) |
| Kiểm thử chạy binary thật với Docker | `tests/integration/<miền>/` (`//go:build integration`), harness dùng chung ở `tests/integration/harness` |
| Kiểm tra wiring của entrypoint | `tests/prodwiring/`, `tests/proddesktopwiring/` |
| Helper kiểm thử dùng chung, harness `TestMain` | `internal/testutil/` (chỉ file test và `tests/` được import) |
| Fixture | `testdata/` của package; dùng chung ở `tests/testdata/`, `tests/fixtures/`, `tests/integration/testdata/` |
| Kiểm thử frontend | `desktop/frontend/tests/` |

### Các quy tắc vệ sinh mã kiểm thử (Test Hygiene Rules)

- **Đảm bảo tính cô lập (hermetic)** — không phụ thuộc vào dự án local của user, không phụ thuộc vào trạng thái container thực tế.
- **Tên fixture trung lập** — sử dụng `sample-project`, tuyệt đối không dùng tên dự án cụ thể của máy lập trình viên.
- **Ưu tiên Mock thay vì gọi mạng thật** — inject các HTTP transport mock; sử dụng fake `RoundTripper`.
- **Cô lập thư mục `GOVARD_HOME_DIR`** — các kiểm thử cần trạng thái runtime phải sử dụng thiết lập `TestMain` riêng.
- **Kiểm soát dịch vụ ngoài** — viết các kiểm thử có điều kiện rõ ràng để bỏ qua (skip) nếu không có dịch vụ thật.

### Export mã nội bộ phục vụ kiểm thử

Kiểm thử đơn vị đặt cạnh package mà nó kiểm tra trong `internal/<pkg>/`.

1. Ưu tiên test cùng package (`package <pkg>`) khi không tạo import cycle để gọi trực tiếp helper unexported.
2. `package <pkg>_test` bên ngoài truy cập mã unexported qua wrapper `ForTest` khai báo trong `internal/<pkg>/export_test.go`. File này là `package <pkg>` nhưng chỉ được biên dịch khi chạy `go test`, nên wrapper không bao giờ vào bản build.
3. Wrapper `ForTest` chỉ được nằm trong file production khi có kiểm thử của package khác, hoặc mã production, gọi nó. Nếu không, `TestNoForTestWrapperServesOnlyItsOwnPackage` sẽ fail. Xoá wrapper khi không còn caller.

```go
// internal/cmd/thing.go (production)
func buildThing(...) { ... }

// internal/cmd/export_test.go (package cmd, chỉ khi build test)
func BuildThingForTest(...) { return buildThing(...) }

// internal/cmd/thing_test.go (package cmd_test)
result := cmd.BuildThingForTest(...)
```

Khi chuyển một wrapper, chạy cả `go vet ./...` và `go vet -tags integration ./tests/integration/...`: `go build` không biên dịch kiểm thử, và chỉ lệnh thứ hai thấy được caller trong bộ kiểm thử tích hợp.

---

## Kiến trúc CLI

Khi thêm mới hoặc sửa đổi một lệnh CLI:

1. Định nghĩa cấu trúc lệnh tại `internal/cmd/<area>.go`.
2. Đăng ký lệnh với `rootCmd.AddCommand(...)` (hoặc nhóm lệnh con tương ứng).
3. Đảm bảo các cờ (flags) được định nghĩa rõ ràng kèm trợ giúp cụ thể.
4. Trả về lỗi kèm ngữ cảnh rõ ràng: `fmt.Errorf("operation: %w", err)`.
5. Bổ sung/điều chỉnh kiểm thử cạnh package sở hữu, hoặc trong `tests/cli` cho luồng CLI đa package.
6. Cập nhật tài liệu hướng dẫn nếu lệnh hoặc cờ đó thay đổi giao diện sử dụng với user.

---

## Tiêu chuẩn viết code (Coding Standards)

| Quy tắc | Ghi chú |
| :--- | :--- |
| **Chạy `gofmt` sau mỗi chỉnh sửa** | Chạy `gofmt -s -w` trên các file Go có thay đổi |
| **Chỉ sử dụng mã ASCII** | Trừ khi file đó đã yêu cầu ký tự Unicode từ trước |
| **Helper nhỏ gọn và thuần túy (pure)** | Áp dụng cho các logic parse hoặc định dạng (formatting) |
| **Phân nhánh hệ điều hành rõ ràng** | Sử dụng `runtime.GOOS`, `runtime.GOARCH` |
| **Không nuốt lỗi (No swallowed errors)** | Các luồng quan trọng (mạng, file, process) phải báo lỗi cụ thể |
| **Giữ vững phong cách pterm UX** | Đồng bộ phong cách hiển thị và trợ giúp lệnh |

---

## Hướng dẫn về Bảo mật (Security Guidelines)

- Không thêm dependencies mới nếu không thực sự đem lại lợi ích rõ rệt — ưu tiên thư viện chuẩn (stdlib) của Go.
- Không bao giờ log lại thông tin nhạy cảm, token, private key, hay mật khẩu DB.
- Đối với các lệnh tương tác Remote/SSH/DB: cấu hình các giá trị mặc định an toàn, yêu cầu xác nhận rõ ràng với các lệnh ghi dữ liệu.

---

## Quy tắc đóng góp

Trước khi đánh dấu công việc hoàn tất:

1. Chạy các kiểm thử liên quan đến vùng code thay đổi.
2. Chạy `gofmt -s -l .` — kết quả trả về phải rỗng đối với các file Go có sửa đổi.
3. Cập nhật các tài liệu hướng dẫn trong `docs/*.md` tương ứng khi hành vi thay đổi.
4. Kiểm tra `git status` để tránh commit nhầm các file ngoài ý muốn.
5. Đảm bảo thông tin trợ giúp/cờ của lệnh hoạt động nhất quán.

---

## Cửa ải chất lượng của CI (CI Quality Gates)

| Công việc | Lệnh chạy | Mô tả |
| :--- | :--- | :--- |
| Quality Checks (Vet + Format) | `make vet lint`, gofmt check, `make generate-check` | Mỗi lần chạy |
| Fast Tests (Frontend + Unit) | `make font-check frontend test-unit test-frontend` | Mỗi lần chạy |
| Build Binaries | `make build` | Mỗi lần chạy |
| Core Contract (no Docker) | `make core-contract` (cùng lệnh container như CI) | Mỗi lần chạy |
| Integration Tests | `make build-test-binary test-integration-ci` | Hằng đêm, chạy tay, hoặc `GOVARD_CI=full` |
| Release Snapshot | `make bindings-check lint-desktop`, GoReleaser `--snapshot` | `GOVARD_CI=full` |
| Docs Build Check | `make docs-check` (trong `.github/workflows/docs-check.yml`) | Pull request đổi `docs/**` hoặc workflow của nó |

Hệ thống CI theo dõi các nhánh `main`, `master`, và `develop`. Nhánh mặc định là `master`.

### Các bước xác minh và GOVARD_CI

`.maestro/guard.json` liệt kê các lệnh một lần push phải vượt qua:

```bash
maestro-guard verify   # chạy danh sách trên cây sạch, ghi biên nhận theo tree
```

Gồm `make bindings-check`, `make frontend`, `make test`, `make build`, `make
core-contract` và `make docs-check`. Một push không có biên nhận cho tree của
nó bị guard chặn; cây bẩn bị từ chối, và bước làm đổi file đã theo dõi hoặc
dịch chuyển `HEAD` sẽ làm lần chạy thất bại. `make docs-check` chạy bốn lệnh
mà workflow Docs Build Check chạy, và `make core-contract` biên dịch ra đường
dẫn tạm rồi chạy cùng lệnh container như job Core Contract.

`GOVARD_CI` là một biến kho lưu trữ có ba giá trị: `off` bỏ qua các job nhanh
trên push và pull request không từ fork, `fast` là mức chạy hiện tại và là giá
trị khi biến thiếu hoặc không nhận ra, còn `full` thêm Integration Tests,
Release Snapshot và bước hành vi frontend. Pull request từ fork và Dependabot
luôn chạy ít nhất `fast`, còn chạy hằng đêm và chạy tay vẫn bật. Khi mọi job bị
bỏ qua, `Verify` vẫn xanh và ghi "Checks paused: GOVARD_CI is off" vào phần tóm
tắt lần chạy.

Trước khi gắn thẻ phát hành, hãy chạy workflow CI thủ công trên commit đó và
chờ xanh: Release không chạy kiểm thử nào. Khi nhánh nền dịch chuyển, hãy
rebase cục bộ và force-push nhánh của bạn; đừng dùng nút Update branch của
GitHub vì nó tạo một merge commit chưa được xác minh cục bộ.

---

## Quy tắc cập nhật tài liệu

Cập nhật `README.md` khi thay đổi ảnh hưởng đến:
- Quy trình cài đặt hoặc cập nhật.
- Tên lệnh hoặc các cờ tham số.
- Cách thức sử dụng bản phát hành.

Cập nhật tài liệu chuyên biệt tại `docs/*.md` khi thay đổi ảnh hưởng đến:
- Tên lệnh, tên viết tắt, hoặc cờ tham số.
- Hành vi hoặc phân tầng của cấu hình.
- Các quy trình remote/sync/DB.
- Khả năng hỗ trợ framework hoặc cấu hình runtime mặc định.
- Hành vi trên Desktop hoặc quy trình kiểm thử.

**Nếu hành vi hệ thống thay đổi nhưng tài liệu không được cập nhật → coi như công việc chưa hoàn thành.**

---

## Danh sách tự kiểm tra (Pre-Completion Checklist)

- [ ] Chạy `go test` trên vùng ảnh hưởng thành công.
- [ ] Chạy `gofmt -s -l .` không hiển thị file Go nào có sửa đổi.
- [ ] Thông tin trợ giúp/cờ của lệnh hoạt động nhất quán.
- [ ] Đã cập nhật file `README.md` nếu cần.
- [ ] Đã cập nhật các tài liệu liên quan tại `docs/*.md`.
- [ ] Đã kiểm tra `git status` tránh commit nhầm file.

---

[Kiến trúc](/vi/developer/architecture) | [FAQ](/vi/more/faq)
