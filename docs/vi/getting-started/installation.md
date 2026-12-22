---
title: Cài đặt Govard trên Linux & macOS
description: Cài đặt Govard qua gói .deb, make install, hoặc self-update. Hướng dẫn các kênh cài đặt và cách tránh xung đột binary.
---

# Cài đặt

Trang này hướng dẫn tất cả các phương pháp cài đặt Govard trên Linux và macOS.

::: warning QUAN TRỌNG
Không nên trộn lẫn các kênh cài đặt trên cùng một máy (ví dụ: `.deb` + `make install` + `self-update` ở các đường dẫn khác nhau). Chỉ sử dụng **một kênh duy nhất** để tránh xung đột binary trong `/usr/bin` và `/usr/local/bin`.
:::

---

## 🚀 Cài đặt một dòng lệnh (Linux/macOS)

Cài đặt phiên bản release mới nhất bằng một lệnh duy nhất:

```bash
curl -fsSL https://raw.githubusercontent.com/ddtcorex/govard/master/install.sh | bash
```

Sử dụng `wget`:

```bash
wget -qO- https://raw.githubusercontent.com/ddtcorex/govard/master/install.sh | bash
```

### Các tùy chọn cài đặt phổ biến

```bash
# Cài vào ~/.local/bin (không cần sudo)
curl -fsSL https://raw.githubusercontent.com/ddtcorex/govard/master/install.sh | bash -s -- --local

# Build từ source (tự động cài Go 1.27.5 nếu cần)
curl -fsSL https://raw.githubusercontent.com/ddtcorex/govard/master/install.sh | bash -s -- --source

# Chỉ cài CLI (bắt buộc với Ubuntu 20.04)
curl -fsSL https://raw.githubusercontent.com/ddtcorex/govard/master/install.sh | bash -s -- --cli-only
```

Mặc định, script sẽ cài `govard` (CLI) và, trên Linux khi có `WebKitGTK 6.0`, cả `govard-desktop` (Desktop app) vào `/usr/local/bin` rồi:
- Tự động phát hiện và cài đặt system dependencies cần thiết.
- Khởi chạy các global services.
- Cấu hình SSL trust.
- Trên Linux, tự động fallback sang package `.deb` riêng của `govard-desktop` nếu archive độc lập không có sẵn trong bản release.

Govard Desktop cần WebKitGTK 6.0 và GTK 4, có sẵn từ Ubuntu 24.04+ và Debian 13+. Ubuntu 22.04, Debian 12 và các bản cũ hơn, cùng mọi nền tảng không phải Linux, chỉ cài được CLI: script tự nhận diện và bỏ qua Desktop, còn `--cli-only` để chủ động bỏ qua ở bất kỳ đâu.

---

## 📦 Release Installers

Mỗi release được gắn tag đều publish hai package Linux riêng biệt.

Tải từ [trang releases](https://github.com/ddtcorex/govard/releases):

### Linux (`.deb`)

Chỉ CLI (bao gồm Ubuntu 20.04):

```bash
sudo apt install ./govard_<version>_linux_<arch>.deb
```

CLI + Desktop (WebKitGTK 6.0 / Ubuntu 24.04+, Debian 13+):

```bash
sudo apt install ./govard_<version>_linux_<arch>.deb ./govard-desktop_<version>_linux_<arch>.deb
```

### Kênh package (CloudSmith)

```bash
# Debian/Ubuntu qua CloudSmith (setup repo một lần, rồi cài)
curl -1sLf https://dl.cloudsmith.io/public/ddtcorex/govard-deb/setup.deb.sh | sudo -E bash
sudo apt install govard

# Fedora/RHEL qua CloudSmith (setup repo một lần, rồi cài)
curl -1sLf https://dl.cloudsmith.io/public/ddtcorex/govard-rpm/setup.rpm.sh | sudo -E bash
sudo dnf install govard

# Alpine qua CloudSmith (setup repo một lần, rồi cài)
curl -1sLf https://dl.cloudsmith.io/public/ddtcorex/govard-apk/setup.alpine.sh | sudo -E bash
sudo apk add govard
```

### macOS (`.pkg`)

```bash
sudo installer -pkg govard_<version>_Darwin_arm64.pkg -target /
```

---

## 🔧 Build từ Source

### Điều kiện tiên quyết

Đảm bảo bạn đã cài đặt các công cụ sau:

| Công cụ | Phiên bản yêu cầu |
| :--- | :--- |
| Go | `1.27.5+` |
| Node.js | `26+` |
| pnpm | 12.x (chỉ cho frontend desktop) |
| golangci-lint | v2.15+ |
| Docker + Docker Compose | Bản mới nhất (chỉ cho lệnh stack — bản thân CLI không phụ thuộc Docker) |
| Wails | `v3` dưới dạng Go module tool (chỉ khi phát triển desktop, không cần cài global) |

### Cài đặt từ Source

```bash
git clone https://github.com/ddtcorex/govard.git
cd govard
./install.sh --source
```

### Thiết lập cho local development

1. **Cài đặt Go 1.27.5+** từ [go.dev](https://go.dev/dl/)

2. **Kích hoạt pnpm** qua Corepack:
   ```bash
   corepack enable pnpm
   pnpm --version
   ```

3. **Cài đặt golangci-lint**:
   ```bash
   curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/master/install.sh | sh -s -- -b $(go env GOPATH)/bin
   ```

4. **Phát triển desktop** không cần cài Wails: runtime và CLI của nó là Go module tool trong `go.mod`, nên `go tool wails3 generate bindings` chạy được ngay từ bản clone. Trên Linux cần cài header build:
   ```bash
   sudo apt install libgtk-4-dev libwebkitgtk-6.0-dev
   ```

Không cần quyền `sudo` — bạn có thể cài đặt mọi thứ ở local và cập nhật biến `PATH`.

---

## 🐳 Docker Images

Govard dùng hai loại image. Image do Govard tự build được publish dưới
`ddtcorex/govard-*`, và `GOVARD_IMAGE_REPOSITORY` chỉ đổi tiền tố của những
image đó. Các service còn lại dùng image chính thức từ upstream.

**Image do Govard build**

- PHP: `php`, `php-magento1` và `php-magento2` cùng các biến thể `-debug`
  (Xdebug), build từ một Dockerfile duy nhất với build args thay vì các thư
  mục phân chia theo version.
  - PHP 8.1, PHP 8.2 và image 8.3 legacy build trên base Alpine 3.19, được ghìm
    lại cho `esconfig.xsd` của Magento. PHP 8.3 (hiện hành), 8.4 và 8.5 build
    trên base Alpine hiện hành.
  - Magento 2 dưới 2.4.8 và Mage-OS dưới 1.1.0, hoặc dự án không có
    `framework_version`, với PHP 8.3 sẽ render `php-magento2:8.3-legacy`. Các
    phiên bản mới hơn render `php-magento2:8.3`.
- Web server: `nginx` và `apache` (đổi UID người dùng host và cấu hình theo
  template).
- Search: `opensearch` và `elasticsearch`, có thêm plugin `analysis-icu` và
  `analysis-phonetic`.
- Hỗ trợ: `dnsmasq` và `sshd`.

**Image chính thức**

`mariadb:<version>`, `mysql:<version>`, `redis:<version>-alpine`,
`valkey/valkey:<version>`, `rabbitmq:<version>-management-alpine` và
`varnish:<version>` được pull trực tiếp từ upstream và không bị đổi theo
`GOVARD_IMAGE_REPOSITORY`.

```bash
# Image PHP tiêu chuẩn
docker build -f docker/php/Dockerfile \
  -t ddtcorex/govard-php:8.4 \
  --build-arg PHP_VERSION=8.4 \
  docker/php

# Image PHP tối ưu hóa riêng cho Magento 2
docker build -f docker/php/magento2/Dockerfile \
  -t ddtcorex/govard-php-magento2:8.4 \
  --build-arg PHP_VERSION=8.4 \
  docker/php
```

---

## 🖥️ Shell Completions

Release archives đóng gói sẵn scripts completion trong thư mục `completion/`, và package `.deb` tự cài chúng (bash, fish, zsh). Với các kênh cài khác, sinh từ binary:

```bash
govard completion bash > /etc/bash_completion.d/govard   # root
govard completion zsh > "${fpath[1]}/_govard"
govard completion fish > ~/.config/fish/completions/govard.fish
govard completion powershell | Out-String | Invoke-Expression
```

---

## 🔄 Cập nhật Govard

```bash
govard self-update
```

Lệnh `self-update` tự động tải về release artifact phù hợp với nền tảng, **xác minh mã băm SHA-256 checksum**, và thay thế các file binary đã cài đặt một cách atomic (`govard` + `govard-desktop`).

---

## ✅ Xác minh cài đặt

```bash
govard version
govard doctor
```

Lệnh `govard doctor` chạy các chẩn đoán hệ thống (system diagnostics) bao gồm kiểm tra Docker, DNS, ports và SSL trust store.

Các bản tải release (`install.sh` và npm) đều được xác minh sha256 với `checksums.txt` trước khi cài đặt; nếu hash không khớp, quá trình cài đặt dừng ngay. Không có flag bỏ qua bước kiểm tra này theo thiết kế.

---

**[← Trang chủ](/vi/)** | **[Dự án đầu tiên →](/vi/getting-started/getting-started)**
