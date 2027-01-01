# DevStack 1.0.6 · Windows 10/11 x64

## 1.0.6 · Smart Domain

- Dừng dịch vụ, vào **Cài đặt → Smart Domain** và bật tự nhận diện nếu bạn tin cậy mã nguồn trong `www`. Chọn đuôi mặc định **.test**, **.dev.test**, **.local** hoặc **.localhost**. Đổi đuôi không đổi tên miền đã lưu của dự án hiện có.
- DevStack nhận diện thư mục có tên hợp lệ như `www/shop/public/index.php` hoặc `www/blog/web/index.html`. Hỗ trợ `public`, `web`, `htdocs`. Không tự chạy script Node.js, không dùng thư mục gốc kho mã làm web root. Dự án bên ngoài vẫn dùng Liên kết thư mục.
- Khi Caddy chạy, DevStack kiểm tra thay đổi khoảng 3 giây một lần và cập nhật tuyến khi thêm, đổi tên hoặc gỡ thư mục. Website tự nhận diện dùng phiên bản PHP của localhost. Lưu chỉnh sửa sẽ tạo `devstack.yaml` để cố định cấu hình.
- HTTPS mặc định bật cho website tự nhận diện. Dùng **Cài đặt → HTTPS cục bộ** để tin cậy CA nếu bạn kiểm soát máy chủ. Xem tình trạng DNS, hosts và chứng chỉ trong **Sức khỏe hệ thống**.
- Tùy chọn tự đồng bộ chỉ sửa khối DevStack trong hosts khi có quyền ghi và sao lưu trước mỗi thay đổi. Nếu Windows yêu cầu quyền quản trị, vào **Dự án → Đồng bộ hosts** để áp dụng nhiều tên miền trong một lần. Đuôi .localhost được bỏ qua. Lệnh `ds hosts status` kiểm tra trạng thái mà không ghi tệp.

Tự nhận diện và tự ghi hosts mặc định tắt. Chủ động bật từng tùy chọn khi cần.

## 1.0.5 · Runtime Optimization

- Trong **Cài đặt → Hiệu năng PHP**, chọn Eco (1 worker), Balanced (1–4), Performance (2–8) hoặc Custom (1 đến mức tối đa tự chọn, không quá 8). Balanced là mặc định cho cài đặt mới. Giới hạn cũ đã lưu được giữ dưới dạng Custom.
- Mỗi nhóm có một cổng FastCGI cố định. DevStack thêm worker khi mọi worker đều bận và thu hồi worker dư sau 60 giây rảnh. Worker bị thoát được thay riêng. Yêu cầu đang chạy trên worker gặp lỗi có thể bị ngắt.
- DevStack dùng Windows Job Objects để dọn tiến trình PHP và Caddy do phiên bản này khởi chạy khi bộ quản lý thoát. Không tự kết thúc tiến trình lạ đang chiếm cổng.
- Xem CPU, RAM, số worker bận, tổng yêu cầu FastCGI và số lần khôi phục từ khi nhóm bắt đầu ở **Dịch vụ**. Lệnh `ds status` cũng hiển thị số liệu worker.
- Khi Caddy đang chạy, DevStack theo dõi thay đổi tệp INI riêng của các dự án hiện có và cập nhật nhóm PHP cùng tuyến Caddy. Thay đổi nhóm có thể làm gián đoạn ngắn các yêu cầu đang chạy.

## 1.0.4 · Shared PHP Runtime

DevStack có thể dùng chung PHP FastCGI cho localhost và các dự án trong hoặc ngoài `www`. Mỗi website giữ tên miền và thư mục gốc riêng. Vào **Dự án → Sửa → Chế độ PHP** để chọn cách chạy.

- **Auto** mặc định cho cả dự án cũ. Các site cùng phiên bản PHP và không có tệp INI riêng dùng chung một nhóm. Dự án có `config/php-<tên>.ini` chạy riêng.
- **Shared** dùng chung như Auto. Nếu có tệp INI riêng, chỉ ghép với dự án khác cũng chọn Shared, cùng phiên bản và có nội dung INI giống hệt.
- **Isolated** luôn có tiến trình riêng. Chọn chế độ này nếu cần khởi động lại PHP độc lập.

Trong **Cài đặt**, chọn tối đa 1–4 worker cho mỗi nhóm sau khi dừng dịch vụ. Mặc định là 2. Số worker thực tế bằng số dự án trong nhóm, tối thiểu 1 và không vượt giới hạn. Localhost không làm tăng số worker. Caddy ưu tiên worker có ít kết nối đang hoạt động. DevStack giữ cổng của mỗi dự án để dùng khi cần thêm worker hoặc tách nhóm.

Mở **Tổng quan** hoặc **Dịch vụ** và bung danh sách site để xem các dự án dùng chung. Lệnh chạy, dừng, khởi động lại và xem log theo tên cũ `php-<tên>` áp dụng cho cả nhóm. Nếu chỉnh tệp INI riêng bằng tay, hãy dừng toàn bộ dịch vụ trước rồi chạy lại để Caddy cập nhật tuyến FastCGI.

```powershell
.\ds.exe php mode shop isolated
.\ds.exe php mode shop shared
.\ds.exe php mode shop auto
.\ds.exe status
```

## 1.0.3 · PHP Upload Fix

- DevStack cấu hình `upload_tmp_dir` và `sys_temp_dir` trong thư mục `tmp` của bản cài cho PHP-CGI, CLI và tiến trình PHP con của Laravel. Bản sửa xử lý lỗi `UPLOAD_ERR_NO_TMP_DIR` (mã 6) khi máy chủ con thiếu TEMP và TMP.
- Khi khởi động bộ quản lý, cài PHP hoặc tạo cấu hình chạy, DevStack tạo lại thư mục tạm nếu thiếu và cập nhật đường dẫn do DevStack quản lý. Với `bin/php/<phiên bản>/php.ini` đã có, DevStack sao lưu vào `config/php-<phiên bản>-before-upload-*.ini.bak` trước khi bổ sung giá trị mặc định. Đặt tùy chỉnh bên dưới khối DevStack. Thiết lập riêng có hiệu lực sau giá trị mặc định. Các tệp cấu hình theo dự án tiếp tục áp dụng cho CLI và CGI do DevStack khởi chạy.
- Sau nâng cấp, mở lại DevStack và **dừng rồi chạy lại** các phiên `php artisan serve` hoặc `composer run dev` mở bên ngoài DevStack. Kiểm tra mục **Sức khỏe hệ thống → Tải tệp PHP** hoặc chạy `ds health`. Nếu còn lỗi, kiểm tra quyền ghi thư mục tạm, `file_uploads`, `open_basedir` và các tệp INI tùy chỉnh. Không cần cấp quyền ghi cho thư mục Windows.

## 1.0.2 · Local Domain

- Chọn **Dự án → Liên kết thư mục ngoài www**, chọn thư mục gốc và kiểm tra tên, phiên bản cùng thư mục web trước khi lưu. DevStack nhận diện Laravel qua `artisan`, dùng `public/index.php` và phục vụ qua Caddy. Dự án PHP cũng có thể dùng web hoặc htdocs. Hỗ trợ Node.js với server.js hoặc script dev/start. Chỉ liên kết mã nguồn tin cậy vì dịch vụ đang chạy có thể khởi động dự án ngay.
- Lệnh tương đương là `ds link "D:\\Projects\\my-app" my-app my-app.test http alias`. Đối số alias giữ localhost hoạt động ở chế độ tự động, đồng thời chuyển localhost/my-app tới tên miền mới. Lệnh `ds unlink my-app` gỡ tệp cấu hình trong `config/links`, giữ nguyên mã nguồn. Nếu thư mục bị di chuyển, kiểm tra trong Sức khỏe hệ thống, gỡ liên kết cũ rồi liên kết lại.
- Khi lưu tên miền .test, giao diện đề nghị đồng bộ hosts. Xem danh sách và xác nhận quyền quản trị của Windows. Qua CLI, dùng `ds hosts preview` rồi `ds hosts apply` từ cửa sổ quản trị. Đồng bộ lại khi đổi tên hoặc gỡ dự án. DevStack chỉ quản lý khối BEGIN DEVSTACK và sao lưu trước khi sửa. Liên kết thư mục không tự thay đổi .env, hãy đặt APP_URL của Laravel cho khớp nếu cần tạo URL bằng CLI.
- Dùng **Sức khỏe hệ thống** hoặc `ds health` để kiểm tra tên miền .test và chứng chỉ khi máy chủ HTTPS đang chạy. Để bật HTTPS, bật tùy chọn trong cấu hình dự án và khởi động Caddy. Chỉ tin cậy CA do chính bạn quản lý trong Cài đặt → HTTPS cục bộ.

## 1.0.1 · CMD nhận lệnh ngay từ cửa sổ đầu tiên

- Vào **Terminal → Đặt mặc định**. Khi đặt profile Windows Terminal hoặc VS Code, giữ dấu chọn **Đồng bộ User PATH** để dùng lệnh trong CMD hoặc PowerShell mở trực tiếp. Nếu chỉ muốn thay profile, bỏ dấu chọn trước khi áp dụng.
- Đã có profile từ bản cũ thì vào **Tích hợp Windows → Đồng bộ DevStack và shims vào User PATH → Bật** một lần, hoặc chạy `.\ds.exe path enable` trong thư mục ứng dụng. Không cần đặt lại profile. DevStack thêm hai thư mục còn thiếu, giữ nguyên các đường dẫn khác và thông báo cho Windows.
- Mở CMD mới từ Windows và chạy `where ds`, `ds version`, `where php` và `php -v` nếu đã cài PHP. Nếu mở CMD từ ứng dụng cũ, khởi động lại ứng dụng đó để lấy môi trường mới. Nếu cần, đăng xuất rồi đăng nhập lại. Lệnh trong PATH hệ thống có thể được ưu tiên.
- Dùng **Kiểm tra lại** hoặc `ds path status` để kiểm tra User PATH và các tệp chuyển tiếp lệnh. Cấu hình profile và PATH được quản lý độc lập. Trước khi di chuyển hoặc gỡ DevStack, dùng `ds path disable` và `ds terminal restore`. Khi tắt đồng bộ, DevStack khôi phục PATH ban đầu hoặc chỉ gỡ các mục do ứng dụng thêm nếu có chỉnh sửa khác. Giữ riêng tư bản sao tại `%LOCALAPPDATA%\DevStack\path.json`.

## Bắt đầu với 1.0.0

- Tải từ [GitHub Releases](https://github.com/Hac-Phong/DevStack/releases). Dùng **setup-x64.exe** để cài cho tài khoản hiện tại hoặc giải nén **windows-x64.zip** vào thư mục có quyền ghi và mở `DevStack.exe`. Cần WebView2 Runtime. Bản phát hành này chưa ký Authenticode. So sánh kết quả `Get-FileHash` với SHA-256 trên Releases.
- Đang dùng bản portable 0.9.5 beta thì mở **Cập nhật → Kiểm tra ngay** và cài ngay tại đó. Cài sang thư mục khác sẽ tạo môi trường độc lập. Sao lưu dự án, cấu hình và xuất cơ sở dữ liệu trước khi chuyển máy. Bộ gỡ giữ lại các thư mục dữ liệu tự tạo.
- Nhấn **Ctrl+K** để tìm trang, nhật ký hoặc dự án, gõ tiếng Việt có dấu hoặc không dấu. Chọn bằng ↑ ↓ và Enter, đóng bằng Esc. Tổng quan hiển thị CPU, RAM của dịch vụ và dự án gần đây. Có thể đổi tiếng Việt và tiếng Anh cho thanh điều hướng và phần tổng quan.
- Nhấn **Ctrl+Shift+N** để tạo dự án. Có thêm Symfony và CodeIgniter 4. Cài PHP và Composer cho mẫu PHP framework, Node.js cho các mẫu JavaScript. Composer và npm có thể chạy mã cài đặt của gói. Chỉ dùng nguồn tin cậy. Cài Git nếu chọn khởi tạo kho.
- **Tạo database** cần MySQL đang chạy và tên database mới. Tài khoản riêng được cấp SELECT, INSERT, UPDATE và DELETE trong database đó. Thực hiện migration bằng tài khoản có quyền thay đổi cấu trúc. Kiểm tra `.env` hoặc `.env.local` với Symfony trước khi chạy. Hoàn tất cấu hình WordPress qua trình cài của WordPress. Nếu bước cấu hình sau tạo dự án thất bại, kiểm tra thư mục và database trước khi thử lại.
- Trong trình quản lý database, chọn MySQL hoặc MariaDB cục bộ đã bật. Bôi đen SQL rồi nhấn **Ctrl+Enter** để chạy riêng đoạn chọn. Nếu không chọn, lệnh áp dụng cho toàn bộ nội dung. Mở khóa và xác nhận khi ghi. Tài khoản và một số tiện ích quản trị chỉ hỗ trợ MySQL.
- Trong **Kho gói**, tìm Bun, Mailpit, Meilisearch và Adminer. Dọn bộ nhớ đệm chỉ xóa bản tải khớp mã băm của gói đã cài. Nếu tải lỗi, chọn cài lại. Trong Terminal, dùng `ds run - bun --version`, `ds run - mailpit` (web 8025, SMTP 1025), `ds run - meilisearch` (7700) hoặc `ds run - adminer` (9080, cần PHP). Mặc định các dịch vụ này nghe trên 127.0.0.1. Dừng bằng Ctrl+C.
- MinIO và Memcached dùng tệp Windows do bạn cung cấp và xác minh. Đặt vào `bin/minio/<phiên bản>/minio.exe` hoặc `bin/memcached/<phiên bản>/memcached.exe`, dùng phiên bản dạng x.y.z. Chạy `ds run - minio` hoặc `ds run - memcached`. Đặt thông tin đăng nhập riêng cho MinIO trước khi dùng.

## 0.9.5 beta · Cập nhật từ GitHub Releases

- Vào **Cập nhật** để xem phiên bản đang dùng, ghi chú phát hành và kích thước ZIP. DevStack kiểm tra khi mở và sau mỗi 6 giờ. Có thể tắt tự kiểm tra hoặc bấm **Kiểm tra ngay**. Kênh Stable chỉ nhận bản chính thức. Beta nhận cả bản thử nghiệm và bản chính thức. Đổi kênh không hạ phiên bản.
- Từ 1.0.0, DevStack kiểm tra và tải bản phát hành công khai trực tiếp từ GitHub. Nếu GitHub giới hạn lượt truy cập hoặc kho chuyển sang riêng tư, DevStack có thể dùng [GitHub CLI](https://cli.github.com/) đã đăng nhập. Bản 0.9.5 beta cần GitHub CLI để nâng cấp tự động. DevStack tìm `tools/github-cli/gh.exe` trong thư mục ứng dụng rồi tìm `gh.exe` trong PATH. ZIP không kèm GitHub CLI.
- Lưu công việc trong Terminal trước khi bấm **Cài đặt và mở lại**. DevStack kiểm tra lại phiên bản, kích thước và SHA-256 do GitHub cung cấp. Sau khi tải xong, ứng dụng dừng dịch vụ, thoát, lưu các tệp ứng dụng cũ vào `updates/<phiên bản cũ>-<mã>/backup` rồi thay tệp và mở lại theo chính sách khởi động. Các thư mục config, data, bin, packages và www không thuộc gói cập nhật.
- Nếu thay tệp lỗi, CLI trả sai phiên bản hoặc giao diện mới không phản hồi trong 60 giây, bộ cập nhật thử khôi phục tệp cũ. Khi cần phục hồi thủ công, thoát hẳn ứng dụng và bộ quản lý rồi chép các tệp ở cấp gốc của thư mục backup vào thư mục cài đặt. Xem `error.txt` trong thư mục cập nhật nếu có. Bản sao lưu này chỉ chứa ứng dụng, hãy sao lưu dự án và cơ sở dữ liệu riêng.
- Nếu nâng từ 0.9.4 trở xuống, thay hai tệp EXE thủ công một lần sau khi thoát hẳn. Các lần nâng cấp tiếp theo có thể thực hiện ngay trong DevStack.

## 0.9.4 beta · Chẩn đoán và nhật ký

- Chọn **Chẩn đoán** hoặc **Sức khỏe hệ thống** để kiểm tra cấu hình, quyền ghi, dung lượng trống, cổng, dịch vụ và các bản PHP đã cài. Màn hình cảnh báo khi còn dưới 1 GiB. Bấm **Kiểm tra lại** sau khi xử lý.
- DevStack chạy PHP CLI và CGI với cấu hình tương ứng trước khi khởi động PHP. Quá trình kiểm tra nạp các extension đã bật, chỉ dùng gói và DLL đáng tin cậy. Nếu Runtime không tương thích, nút **Tải VC++ x64** mở liên kết của Microsoft. Tự chạy bộ cài rồi thử lại.
- Trong **Nhật ký**, chọn dịch vụ, tìm từ khóa, lọc lỗi hoặc cảnh báo và tạm dừng cập nhật. Màn hình đọc 32 KiB gần nhất mỗi 2,2 giây. DevStack đổi tên log đầu ra dịch vụ thành `.old` khi sắp vượt 8 MiB và chỉ giữ một bản cũ. Windows có thể trì hoãn việc đổi tên nếu tệp đang bị khóa.
- Chọn **Xuất JSON** để lưu kết quả gần nhất hoặc chạy `ds report` để tạo báo cáo mới. Báo cáo loại bỏ log, đường dẫn, tên dự án và mô tả lỗi chi tiết. Dùng `ds health` để xem chi tiết cục bộ. `ds doctor` vẫn là lệnh kiểm tra nhanh.
- Khi nâng cấp, thoát hẳn DevStack và dừng bộ quản lý cũ rồi thay cả `DevStack.exe` và `ds.exe`. Giữ lại thư mục cấu hình, dự án và dữ liệu.

Nếu PHP thoát với mã `0xffffffff` và `logs/php.log` báo `VCRUNTIME140.dll` không tương thích, hãy cập nhật [Microsoft Visual C++ Redistributable x64](https://aka.ms/vs/17/release/vc_redist.x64.exe), rồi khởi động lại PHP. Bản ZIP không kèm thư viện runtime của Windows.

Bản cập nhật tích lũy đến 0.9.3. DevStack.exe là giao diện Wails. ds.exe cung cấp CLI và bộ quản lý dịch vụ. Hai tệp chưa ký số, cần đặt cạnh nhau. Cài PHP, Node.js, MySQL, HeidiSQL và Caddy qua **Kho gói** khi cần.

## Các thay đổi từ 0.8.7 đến 0.9.3

Bản tích lũy 0.9.3 bao gồm cả bảy mốc. Bạn có thể nâng cấp trực tiếp từ 0.8.6. Nếu muốn quay lại sau khi đã lưu thiết lập mới, dùng bản sao cấu hình và dự án trước nâng cấp vì phiên bản cũ có thể từ chối các trường YAML mới. Giữ bản sao dữ liệu mới nhất riêng trước khi quay lại.

| Mốc | Thao tác |
| --- | --- |
| 0.8.7 | Trong **Dịch vụ**, xem PID, CPU, RAM và thời gian chạy. Khi có xung đột, kiểm tra tiến trình đang dùng cổng và chọn cổng trống được đề xuất. |
| 0.8.8 | Vào **Dữ liệu mở rộng** để chọn MariaDB, PostgreSQL, Redis hoặc MongoDB. Mở SQLite trực tiếp để đọc. |
| 0.8.9 | Chọn **Cấu hình PHP** để chuyển PHP mặc định hoặc sửa giới hạn, múi giờ, hiển thị lỗi, OPcache và extension theo phiên bản. |
| 0.9.0 | Dùng **Dự án** để tìm, ghim, nhận diện framework, mở trong VS Code và thêm hoặc sửa dự án khi đang chạy. |
| 0.9.1 | Vào **Web và LAN** để chọn Caddy, Nginx hoặc Apache và chia sẻ một dự án trên mạng riêng. |
| 0.9.2 | Mở **Terminal** với CMD hoặc PowerShell, đổi tên tab bằng nhấp đúp và dùng CLI theo thư mục dự án. |
| 0.9.3 | Dùng nút thu gọn, giao diện sáng/tối, chuyển ngôn ngữ điều hướng VI/EN, tùy chọn khởi động cùng Windows và khôi phục phiên dịch vụ. |

### Khởi động và quản lý dịch vụ

- **Chạy tất cả** thử tiếp các dịch vụ độc lập nếu có gói thiếu, cổng bận hoặc dịch vụ khác lỗi. Khi chỉ một phần khởi động thành công, mở **Dịch vụ** để xem chi tiết và nhật ký. Nếu đổi cổng database, cập nhật thông tin kết nối của ứng dụng và phiên HeidiSQL tương ứng.
- Đánh dấu các dịch vụ cần chạy khi mở ứng dụng rồi bấm **Lưu chính sách**. Với web PHP, chọn PHP và Caddy, thêm máy chủ HTTP nếu đã cấu hình. **Mở lại các dịch vụ** ưu tiên danh sách đang chạy lúc thoát hẳn lần trước. Nếu bấm Dừng trước khi thoát thì danh sách có thể trống. Cấu hình lưu tại `config/startup.yaml`. Tùy chọn tự chạy MySQL cũ vẫn áp dụng khi không mở lại phiên.
- Tùy chọn thử chạy lại áp dụng khi tiến trình thoát bất ngờ. DevStack thử tối đa ba lần cho chuỗi lỗi liên tiếp. Dừng thủ công sẽ hủy thử lại. CPU và RAM tính cho tiến trình chính. Nút mở cùng Windows thay đổi mục khởi động của tài khoản hiện tại. Hãy tắt trước khi di chuyển thư mục.
- Trong **Cấu hình PHP**, chọn phiên bản đã cài. **Đặt mặc định** đổi PHP của localhost và CLI toàn cục. Lệnh trong dự án vẫn ưu tiên bản riêng. Sau khi lưu thông số, khởi động lại các dịch vụ PHP liên quan. Tệp `config/php-<tên>.ini` của dự án có thể ghi đè thiết lập chung. Nếu cần Redis, Imagick hoặc Xdebug, tự chọn DLL x64 NTS đúng phiên bản từ nguồn tin cậy và cài các thư viện phụ thuộc. Kiểm tra PHP sẽ nạp mã trong DLL.
- **Terminal** hỗ trợ Ctrl+Shift+T để tạo tab, Ctrl+Shift cùng phím cộng, trừ hoặc 0 để thay đổi cỡ chữ trong tab. Chọn CMD cho tab mới không thay các profile Windows Terminal và VS Code đã lưu. Nút EN chuyển menu và một số lệnh chính, hướng dẫn chi tiết và thông báo lỗi vẫn chủ yếu bằng tiếng Việt.

### Web, dự án và mạng riêng

- Có thể thêm thư mục qua **Xem và thêm**. Nếu đang chạy Caddy, lưu thay đổi có thể chạy mã dự án mới và khởi động lại máy chủ trong giây lát. Chỉ nhập mã tin cậy. Nếu thiếu runtime sau khi lưu, vào **Kho gói** để cài và khởi động lại dịch vụ bị lỗi.
- Bật tùy chọn chuyển hướng trong dự án để mở `localhost/shop/abc` qua tên miền của shop. Trình duyệt nhận HTTP 302 và cần phân giải được tên miền đích. Tùy chọn này giữ localhost trong chế độ tự động. Nếu localhost đang tắt, chọn tự động hoặc luôn bật trước.
- Dừng các dịch vụ trước khi đổi cấu hình chung. Nginx hoặc Apache xử lý HTTP, chuyển tới Caddy trên cổng nội bộ mặc định 19080. Caddy vẫn đảm nhiệm HTTPS, tên miền và FastCGI. Nếu chỉ có dự án HTTPS và không có localhost thì không cần tiến trình HTTP riêng.
- Chia sẻ LAN mặc định tắt. Chọn một dự án, IPv4 riêng đang gán cho máy và cổng trống, ví dụ 8088. Sau khi khởi động, mở HTTP theo IP và cổng từ máy khác. Tính năng này không tự mở tường lửa hay thêm xác thực. Tắt debug, tránh dùng dữ liệu thật. Kết thúc bằng cách dừng, chọn **Tắt chia sẻ**, lưu và chạy lại.

### Dữ liệu mở rộng

Dừng dịch vụ, chọn phiên bản và cổng rồi **Lưu dịch vụ**. Trở lại **Tổng quan → Cài và chạy tất cả**. Việc tải gói phụ thuộc vào Internet và nhà cung cấp. Dữ liệu và mật khẩu sinh tự động nằm riêng theo loại và phiên bản trong `data`. Chỉ cấp quyền cho tài khoản của bạn. Chọn **Không dùng** để gỡ dịch vụ khỏi danh sách mà giữ dữ liệu.

| Máy chủ | Cổng đề xuất | Thao tác và định dạng |
| --- | --- | --- |
| MariaDB 11.4.12 | 3307 | Cơ sở dữ liệu, sao lưu và phục hồi SQL. Cài HeidiSQL riêng trong Kho gói để mở trình quản lý phiên. |
| PostgreSQL 17.9 | 5432 | Cơ sở dữ liệu, pgAdmin trong gói PostgreSQL và bản sao .dump. |
| Redis 8.12.2 | 6379 | Bản Windows MSYS2 của cộng đồng. Xem keyspace, sao lưu toàn bộ RDB khi chạy. Dừng Redis trước khi phục hồi. Kiểm tra RDB và giữ snapshot cũ dưới đuôi .bak nếu có. |
| MongoDB 8.0.25 | 27017 | Cài kèm mongosh và Database Tools. Tạo database với collection items. Phục hồi .archive theo đúng tên database đã sao lưu. |
| SQLite | Không dùng cổng | Mở tệp ở chế độ chỉ đọc. Mỗi truy vấn trả tối đa 300 hàng. |

Dùng **Kiểm tra** để thử đăng nhập. **Chép .env** chứa mật khẩu quản trị, chỉ dùng cho máy phát triển cá nhân và xóa lịch sử clipboard sau khi dán. Không đưa bí mật lên Git. Các cơ sở dữ liệu mở rộng dùng công cụ dòng lệnh gốc. Phần sửa bảng và quản lý tài khoản tích hợp đầy đủ hơn trong mục MySQL. Chỉ phục hồi tệp tin cậy, sao lưu trước và dùng database đích trống. Không trỏ thẳng đến thư mục dữ liệu Laragon.

### Lệnh tham khảo

Chạy tại thư mục có ds.exe. Thay shop bằng tên dự án đã tạo. Muốn cấu hình Redis bằng dòng lệnh, dừng các dịch vụ trước khi chạy nhóm lệnh thứ hai.

```powershell
.\ds.exe project shop
.\ds.exe run shop php -v
.\ds.exe --json status
.\ds.exe switch-php 8.4.29
```

```powershell
.\ds.exe engine redis 8.12.2 6379
.\ds.exe install stack
.\ds.exe start redis
.\ds.exe dbx redis ping
.\ds.exe dbx redis backup - .\snapshot.rdb
```


## 0.8.6 · Chạy ngay khi chưa tạo dự án

1. Mở **Tổng quan**. Bản cài mới chọn PHP 8.4.29, MySQL 8.4.13.1 và Caddy 2.11.9. Nếu vừa nâng cấp và trước đó tắt MySQL, bấm **Bật MySQL** khi các dịch vụ đã dừng. Cũng có thể chọn phiên bản trong **Cài đặt**.
2. Nhấn **Cài và chạy tất cả** để tải những gói còn thiếu qua Internet, kiểm tra SHA-256 và khởi động. Nếu đã cài đủ, bấm **Chạy tất cả**. Có thể chạy hoặc dừng từng dịch vụ trên cùng màn hình.
3. Bấm **Mở localhost** để đến http://localhost/ hoặc địa chỉ dùng cổng HTTP đã chọn. Không cần chỉnh hosts. Trang mặc định hiển thị phiên bản PHP đang thực thi và cổng MySQL đã cấu hình. Xem trạng thái đăng nhập thực tế của MySQL trên Tổng quan.
4. Bấm **www**. Tạo tệp hello.php ở ngay trong thư mục này, ghi `<?php echo PHP_VERSION;` rồi truy cập http://localhost/hello.php. Với cổng 8080, dùng http://localhost:8080/hello.php. Khi có index.php hoặc index.html, DevStack ưu tiên trang của bạn theo thứ tự đó. Để xem lại trang mặc định, mở /_devstack.
5. Với HTTPS, dùng nút **HTTPS**. Muốn trình duyệt tin cậy chứng chỉ nội bộ, xem phần HTTPS bên dưới. Không bắt buộc cài chứng chỉ để dùng HTTP.

Trang mặc định nằm trong run/localhost, không tạo dự án và không ghi vào www. Localhost phục vụ tệp PHP và tài nguyên web thông dụng ở cấp đầu tiên của www, với tên file Latin, chữ số, dấu chấm, gạch ngang và gạch dưới. Không phục vụ đường dẫn con đến các thư mục dự án. Dùng tên miền riêng của dự án để truy cập website nhiều thư mục. Chỉ đặt mã bạn tin cậy trong thư mục này.

### Tùy chọn localhost

Dừng dịch vụ rồi mở **Cài đặt** để đổi chế độ, phiên bản PHP, cổng PHP FastCGI hoặc HTTPS.

- **Tự động khi chưa có dự án** là mặc định. Sau khi thêm dự án đầu tiên, lần chạy kế tiếp sẽ dùng cấu hình riêng của các dự án.
- **Luôn bật cùng các dự án** giữ localhost khi đã có website khác, mỗi dự án vẫn chọn được phiên bản PHP riêng.
- **Tắt** loại bỏ PHP mặc định và website localhost. Có thể chỉ chạy MySQL.

PHP FastCGI dùng 127.0.0.1:9000, MySQL dùng cổng 3306 và Caddy dùng 80/443 theo mặc định. Nếu cổng bị chiếm, dừng các dịch vụ của DevStack rồi chọn cổng trống trong Cài đặt. Dùng cổng HTTP của Caddy trong trình duyệt. Cổng FastCGI chỉ dành cho máy chủ web.

### PowerShell trong thư mục bản chạy

```powershell
.\ds.exe install stack
.\ds.exe doctor
.\ds.exe start
.\ds.exe status
.\ds.exe logs php
.\ds.exe stop
```

Lệnh install default cũng cài các gói thiếu theo cấu hình hiện tại. Dùng `ds localhost always 8.4.29`, `ds localhost auto` hoặc `ds localhost off` khi đã dừng. Dùng `ds start php`, `ds start mysql` hay `ds start caddy` để chạy riêng. Bật cả PHP và Caddy để xem trang PHP. Bản nâng cấp giữ nguyên lựa chọn MySQL, tên miền và cổng cũ.

## Nâng cấp từ 0.8.1 đến 0.8.6 lên 0.9.3

1. Lưu thay đổi, sao lưu SQL của database quan trọng, đóng các tab terminal, HeidiSQL và chọn **Thoát ứng dụng**. Nếu dùng CLI, chạy `.\ds.exe shutdown` trước khi thay tệp. Không sao chép thư mục dữ liệu khi MySQL còn ghi.
2. Sao lưu riêng bản cũ sau khi đã dừng. Giải nén ZIP vào thư mục tạm. Chép DevStack.exe và ds.exe từ thư mục DevStack vào vị trí cũ. Có thể chép thêm tài liệu, script kiểm thử, catalog và SHA256SUMS.txt. Giữ nguyên data, www, config, bin, packages, backups và run. Không chép đè dữ liệu của phiên bản khác.
3. Mở DevStack và kiểm tra dự án, cổng, phiên bản MySQL. Bản nâng cấp không tự tắt mật khẩu. Không xóa tệp .password, kể cả khi đã chọn mật khẩu trống. Khi quay lại bản cũ cần bật lại mật khẩu ngẫu nhiên trước vì chức năng sao lưu cũ yêu cầu mật khẩu.

## 0.8.2 · MySQL và HeidiSQL

- Khởi động MySQL. Mở **Cơ sở dữ liệu → Mật khẩu & kết nối** hoặc **Cài đặt → Mật khẩu & kết nối**. Dùng **Kiểm tra**, **Đổi mật khẩu**, **Tạo ngẫu nhiên**, **Tắt mật khẩu** hoặc **Bật mật khẩu**. Mật khẩu đặt thủ công gồm 12–64 ký tự Latin, số và các ký hiệu !@%_.+=:-. Chính sách máy chủ có thể từ chối thay đổi.
- Muốn để trống mật khẩu, chọn **Tắt mật khẩu**, đọc cảnh báo, đánh dấu xác nhận và bấm **Xác nhận**. Chỉ sử dụng trên máy phát triển riêng. Dù MySQL chỉ lắng nghe 127.0.0.1, các ứng dụng và tài khoản khác trên máy vẫn có thể vào root và xóa dữ liệu. Không đặt chế độ này trên máy dùng chung.
- DevStack xác minh tài khoản, địa chỉ lắng nghe và thư mục dữ liệu của tiến trình do ứng dụng quản lý. Sau khi đổi, ứng dụng kiểm tra bằng kết nối mới và thử phục hồi nếu có lỗi. Khi bị mất điện giữa chừng, giữ cả .password và .password.next để DevStack đối chiếu ở lần kiểm tra kế tiếp. Tệp mật khẩu là văn bản thuần. Chỉ cho tài khoản của bạn truy cập thư mục DevStack.
- Tùy chọn **Tự kết nối khi mở HeidiSQL** áp dụng riêng cho từng phiên bản và cổng. Nếu đang có mật khẩu, vào **Kết nối HeidiSQL → Mở quản lý phiên** để tạo và lưu một lần phiên tên DevStack trong HeidiSQL, kiểu MariaDB/MySQL (TCP/IP), 127.0.0.1, cổng của DevStack và user root. Lấy mật khẩu bằng **Xem tệp mật khẩu trong Notepad**. Nếu đặt tên phiên khác, điền tên tương ứng trong DevStack. Dùng chữ Latin, số hoặc dấu gạch dưới. Lưu phiên có thể lưu mật khẩu trên máy.
- Khi dùng mật khẩu trống, chỉ cần bật tự kết nối và bấm **Mở HeidiSQL**. DevStack truyền địa chỉ, cổng và database đang chọn, không truyền mật khẩu qua dòng lệnh. Khi thay đổi mật khẩu, tự kết nối sẽ tắt để bạn cập nhật phiên đã lưu rồi bật lại. Nếu HeidiSQL báo Access denied, kiểm tra tên phiên, cổng và mật khẩu cho đúng máy chủ. Phiên thủ công vẫn dùng được khi MySQL tắt.
- Chọn database rồi **Sao chép .env** để chép thông tin Laravel vào clipboard sau khi xác nhận. Dán đúng dự án và xóa clipboard, kể cả lịch sử nếu có. Ứng dụng không tự ghi đè .env. Ưu tiên tài khoản riêng cho ứng dụng. Mục **Cài đặt** có thể bật tự chạy MySQL khi mở giao diện.

## 0.8.3 · Quản lý dữ liệu

- Vào **Cơ sở dữ liệu**, chọn database và mở khóa ghi. **+ Bảng mới**, **Cấu trúc → Thêm cột** và **Đổi tên cột** chèn mẫu vào trình soạn thảo SQL. Sửa tên, kiểu dữ liệu và kiểm tra trước khi bấm **Chạy** rồi xác nhận. Lệnh DDL có thể không hoàn tác được. Lịch sử lưu trong bộ nhớ tối đa 30 câu ngắn trong phiên, xóa khi đổi database hoặc rời màn hình. Không nhập bí mật trong SQL.
- **Tài khoản cục bộ** cho tạo, khóa và mở khóa tài khoản localhost có tiền tố ds_. Cấp SELECT, INSERT, UPDATE, DELETE trên database đang chọn. Khóa áp dụng cho cả tài khoản trên máy chủ. Không thay đổi tài khoản root qua màn hình này.
- Bật **Sao lưu hằng ngày** riêng cho từng database. Bộ quản lý kiểm tra mỗi phút khi MySQL chạy và tạo một tệp mỗi ngày theo giờ máy, tại backups/phiên-bản/tên-database/YYYY-MM-DD.sql. Xem nhật ký hoạt động để biết kết quả. Không tự xóa bản cũ. Tự bảo vệ tệp và kiểm tra dung lượng. Khi tắt máy hoặc dừng MySQL, lịch không chạy. Thử nhập bản sao vào database thử nghiệm trước khi cần phục hồi thật.

## 0.8.4 · Dự án và tên miền

- Khi mở **Dự án**, DevStack quét www. Bấm **Quét lại** khi thêm thư mục. Nhận diện index.php hoặc index.html trong public, web, htdocs, server.js hoặc script dev/start trong package.json. Tên thư mục gồm chữ thường ASCII, số và dấu gạch ngang. Khi quét, ứng dụng chỉ xem cấu trúc thư mục. Chọn **Xem và thêm**, kiểm tra loại máy chủ, cổng và tên miền rồi lưu.
- **Tạo dự án → Mẫu tạo nhanh** có PHP thuần, Node.js, Express, Vue, React, Next.js, Nuxt, Laravel và WordPress. Các mẫu framework cần thư mục mới và Internet. Cài Node.js 22/24 với npm hoặc PHP và Composer trước. Cài Caddy để truy cập tên miền. npm hoặc Composer có thể chạy mã của bên thứ ba. Xem logs/quick.log khi gặp lỗi. Nếu đổi tên miền sau khi tạo, cập nhật allowedHosts hoặc allowedDevOrigins trong cấu hình framework nếu có.
- WordPress dùng gói johnpbloch/wordpress-core trong htdocs. Hoàn tất thiết lập database qua trình cài WordPress. Laravel dùng laravel/laravel. Cập nhật .env, APP_URL và chạy migration phù hợp cho dự án của bạn.
- Tên miền gợi ý là tên-thư-mục.test. Kiểm tra danh sách trước khi bấm **Đồng bộ hosts**. Windows sẽ yêu cầu quyền quản trị cho ds.exe. Nếu cần xem kết quả chi tiết, dùng lệnh hosts apply trong PowerShell quản trị. Với HTTPS, xem mục tin cậy CA bên dưới.

## 0.8.5 · Terminal

- **Chia đôi** hiển thị tab hiện tại và một tab khác còn hoạt động, hoặc mở tab mới nếu chỉ có một phiên. Bấm vào khung để chuyển tiêu điểm. **Gộp** vẫn giữ hai phiên. Dùng dấu X để đóng hẳn một phiên.
- Dùng ↑, ↓, Ctrl+R với PSReadLine hoặc Get-History để tra lệnh. Lưu lâu dài theo cấu hình PSReadLine của người dùng. DevStack không ghi phím bấm vào tệp riêng. Tránh đưa mật khẩu vào lệnh. Mở Terminal từ thẻ dự án rồi chạy ds env để kiểm tra phiên bản PHP và Node.js.

## Đặt DevStack Terminal làm mặc định

1. Giải nén vào một thư mục cố định do tài khoản của bạn quản lý, ví dụ D:\DevStack. Nếu nâng cấp 0.5 hoặc 0.8.0, tắt hẳn ứng dụng cũ bằng ds shutdown, sao lưu dữ liệu, rồi cập nhật hai exe cùng lúc. Không xóa thư mục bin, www, config hoặc data. Cấu hình PHP 0.5 vẫn dùng được.
2. Mở Windows Terminal và VS Code bản ổn định ít nhất một lần. Lưu thay đổi còn đang chỉnh trong settings.json. Dùng tài khoản thường.
3. Mở **DevStack.exe → Terminal → Đặt mặc định → Đặt cho cả hai → Áp dụng**. Có thể đặt riêng hoặc khôi phục từng ứng dụng. Thay đổi chỉ áp dụng khi bạn xác nhận. Xem thông báo riêng cho từng ứng dụng nếu một trong hai chưa sẵn sàng.
4. Mở tab mới trong Windows Terminal hoặc terminal mới trong VS Code. Chạy `ds env`. Các phiên đã mở giữ nguyên môi trường cũ.
5. Nếu Windows còn dùng Console Host, mở **Windows Terminal → Settings → Startup → Default terminal application** và chọn **Windows Terminal** khi hệ điều hành có mục này. DevStack là profile khởi chạy PowerShell trong Windows Terminal. DevStack.exe không đăng ký làm trình giả lập terminal toàn hệ thống. Khi ứng dụng gọi đích danh cmd.exe, tiến trình đó vẫn chạy CMD.

Các lệnh dưới đây tương đương với từng lựa chọn trong giao diện. Chạy từ thư mục DevStack. Chỉ chọn lệnh phù hợp.

```powershell
.\ds.exe terminal default
.\ds.exe terminal default windows
.\ds.exe terminal default vscode
.\ds.exe terminal status
```

Để quay lại thiết lập trước đây, dùng `.\ds.exe terminal restore` hoặc thêm đối số windows hay vscode. Khôi phục trước khi chuyển thư mục hoặc gỡ phần mềm.

- Windows Terminal bản Store sử dụng %LOCALAPPDATA%\Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\settings.json. Bản không đóng gói sử dụng %LOCALAPPDATA%\Microsoft\Windows Terminal\settings.json. Nếu có cả hai, DevStack ưu tiên bản Store. Profile gọi ds.exe shell. DevStack đặt defaultProfile và firstWindowPreference.
- VS Code sử dụng %APPDATA%\Code\User\settings.json. DevStack thêm profile PowerShell với biến môi trường riêng và đặt terminal.integrated.defaultProfile.windows. Workspace, hồ sơ VS Code khác, bản Insiders hoặc môi trường remote có thể ghi đè lựa chọn này.
- Bản sao lưu cho từng tài khoản nằm trong %LOCALAPPDATA%\DevStack\profiles. Giữ thư mục này riêng tư vì cấu hình có thể chứa thông tin nhạy cảm. Nếu chưa có sửa đổi khác, DevStack khôi phục nguyên bản. Khi có thay đổi ngoài DevStack, ứng dụng chỉ gỡ các mục quản lý và giữ tùy chỉnh khác. Nếu chính profile DevStack bị sửa, ứng dụng báo xung đột để tránh ghi đè.
- Trong trang Terminal, mở tối đa 10 tab PowerShell hoặc CMD bằng ConPTY. Tab vẫn hoạt động khi đổi màn hình. Dùng nút Terminal trên thẻ dự án để mở đúng thư mục. Lệnh `.\ds.exe terminal shop` mở phiên trong cửa sổ dòng lệnh hiện tại. Đóng tab sẽ kết thúc phiên đó.
- **Menu chuột phải** là tùy chọn riêng. Dùng `.\ds.exe terminal menu enable` để thêm menu khi bấm phải thư mục, đổi `enable` thành `disable` để gỡ.

## Node.js, PHP và công cụ dòng lệnh

Trong **Kho gói** chọn Node.js 22 hoặc 24. npm và npx đi kèm Node.js. Có thể cài pnpm và Yarn sau khi có Node.js, Composer sau khi có PHP, Git theo gói MinGit. Các gói được tải khi chọn cài đặt. Khi tạo dự án, chọn máy chủ Node.js hoặc PHP. Có thể gắn Node.js riêng cho dự án PHP để chạy công cụ frontend.

Ví dụ chạy hai dịch vụ Node.js với hai phiên bản khác nhau

```powershell
.\ds.exe install caddy@2.11.9
.\ds.exe install node@22.24.0
.\ds.exe install node@24.24.0
.\ds.exe new-node api 22.24.0 api.localhost http dev
.\ds.exe new-node web 24.24.0 web.localhost
.\ds.exe start
```

Dự án mới có server.js và package.json mẫu. Bỏ trống tên script để chạy node server.js hoặc nhập tên như dev để chạy npm run dev. Với ứng dụng sẵn có, cài dependencies trong terminal dự án. Cấu hình ứng dụng lắng nghe trên 127.0.0.1 và đọc biến PORT được cấp. Nếu framework bỏ qua HOST hoặc PORT, phải đặt địa chỉ và cổng tương ứng trong cấu hình của framework. Chỉ chạy dự án tin cậy. DevStack chuyển tiếp HTTP/HTTPS bằng Caddy.

Các ví dụ terminal sau khi đã cài các công cụ tương ứng

```powershell
ds global node 24
ds global php 8.4
ds env
cd "$env:DEVSTACK_HOME\www\api"
node -v
npm -v
cd "$env:DEVSTACK_HOME\www\web"
node -v
```

Mỗi lần gọi lệnh, trình điều hướng trong shims ưu tiên phiên bản ở www/tên/devstack.yaml, sau đó là config/global.yaml, cuối cùng là phiên bản đã cài cao nhất. Dùng phiên bản đầy đủ cho dịch vụ, chẳng hạn `ds node use api 24.24.0`. Dừng dịch vụ trước khi sửa. Đổi thư mục chỉ ảnh hưởng lần gọi lệnh tiếp theo. Các tiến trình đang chạy giữ nguyên phiên bản của chúng. Có thể dùng terminal mặc định khi giao diện đã đóng.

## Quản lý MySQL

1. Cài MySQL, chọn phiên bản trong **Cài đặt**, lưu và chạy dịch vụ. Có thể dùng các lệnh ở mục MySQL bên dưới.
2. Mở **Cơ sở dữ liệu**, chọn database và bảng. Để gắn database vào một dự án, điền tên trong trường Database liên kết. Trường này chỉ chọn database có sẵn. Nút cơ sở dữ liệu trên thẻ dự án mở trình quản lý.
3. Chế độ ban đầu chỉ đọc. Duyệt bảng và view, lọc, sắp xếp theo tiêu đề cột, phân trang 50 dòng, xem cấu trúc và khóa. Tab SQL có tô màu và nhận một lệnh mỗi lần, tối đa 500 dòng kết quả. Dữ liệu nhị phân có thể xem bằng HEX() hoặc HeidiSQL.
4. Để tạo database hoặc chỉnh sửa, chọn **Chỉ đọc → Mở khóa**. Chỉ cột đánh dấu mới được lưu. Sửa và xóa cần đủ khóa chính, hỗ trợ khóa ghép. Không chỉnh khóa chính qua biểu mẫu. Kiểm tra kỹ câu SQL và đối tượng trước khi xác nhận. Các lệnh chạy với quyền root của MySQL cục bộ. Chế độ chỉ đọc giúp tránh thao tác nhầm, không phải môi trường cách ly SQL không tin cậy.
5. **Xuất trang** lưu kết quả hiện tại dưới dạng JSON hoặc CSV. JSON giữ NULL và biểu diễn giá trị khác dưới dạng chuỗi. CSV chuyển NULL thành ô trống. Xem CSV như dữ liệu văn bản nếu có ô bắt đầu bằng dấu công thức. Nhập tệp vào bảng đã tồn tại với tiêu đề trùng tên cột hoặc mảng JSON phẳng, tối đa 10.000 dòng và 8 MiB. Giao dịch có thể hoàn tác trên bảng hỗ trợ transaction như InnoDB.
6. **Sao lưu SQL** dùng mysqldump cho database đang chọn. **Nhập SQL** chạy tệp bằng mysql client và có thể ghi đè dữ liệu. Chỉ nhập nguồn tin cậy và sao lưu trước. Nên khôi phục vào database mới, kiểm tra số dòng và dữ liệu trước khi chuyển dự án. Tệp SQL có thể chứa câu USE trỏ sang database khác.
7. Chọn **Cài và mở HeidiSQL** hoặc **Mở HeidiSQL**. Mở phiên hiện có hoặc chọn **New** trong HeidiSQL. Dùng kiểu MariaDB/MySQL (TCP/IP), host 127.0.0.1, cổng hiển thị ở DevStack (mặc định 3306), user root. Điền mật khẩu như hướng dẫn đầu tài liệu. Để mở độc lập từ CLI, dùng `ds db heidi`.

Trình quản lý tích hợp dành cho MySQL do DevStack quản lý, tên database gồm chữ ASCII, số và dấu gạch dưới. Dùng `ds db schemas`, `ds db tables shop_db`, `ds db rows shop_db users`, `ds db keys shop_db users` hoặc `ds db heidi shop_db`.

## Chạy website đầu tiên

1. Giải nén vào thư mục riêng của tài khoản Windows, ví dụ D:\DevStack. Chọn nơi bạn được phép ghi và người khác không được phép sửa. Dùng tài khoản thường. Máy cần WebView2 Runtime cho giao diện và Visual C++ Redistributable x64 cho PHP và MySQL.
2. Mở DevStack.exe. Cài PHP 8.4 và Caddy trong **Kho gói**. Bản ZIP chỉ chứa trình quản lý. Có thể tạo dự án khi localhost đang chạy.
3. Chọn **Tạo dự án**, nhập tên shop và tên miền shop.localhost. Giữ thư mục public, tắt HTTPS cho lần đầu. Với thư mục mới, ứng dụng tạo trang mẫu trong www/shop/public. Với thư mục có sẵn, thư mục web phải tồn tại và ứng dụng giữ nguyên index.php.
4. Chọn **Tổng quan → Chạy tất cả**, mở **Dự án** rồi bấm địa chỉ. Nếu trình duyệt không phân giải .localhost, sử dụng .test và làm theo mục tên miền.
5. Đóng cửa sổ bằng nút X để thu vào khay hệ thống. Chọn **Thoát ứng dụng** hoặc **Dừng và thoát** ở khay trước khi di chuyển thư mục. Dừng tất cả trước khi sửa cấu hình, thêm dự án hoặc đổi phiên bản.

Các lệnh tương đương trong PowerShell tại thư mục đã giải nén

```powershell
.\ds.exe install default
.\ds.exe new shop 8.4.29 shop.localhost
.\ds.exe doctor
.\ds.exe start
.\ds.exe status
.\ds.exe logs php-shop
.\ds.exe stop
.\ds.exe shutdown
```

## Nhiều phiên bản và HTTPS

```powershell
.\ds.exe install php@8.3.38
.\ds.exe new blog 8.3.38 blog.test https
.\ds.exe hosts preview
```

Chỉ khi đồng ý sửa file hosts, mở PowerShell với quyền quản trị tại cùng thư mục và chạy `.\ds.exe hosts apply`. Lệnh tạo bản sao lưu cạnh file hosts, cập nhật khối BEGIN DEVSTACK và từ chối nếu trùng tên bên ngoài khối. Chỉ dùng một bản DevStack quản lý khối này. Chạy lại sau khi đổi tên miền. Gỡ khối với `.\ds.exe hosts remove`. Không chạy toàn bộ ứng dụng với quyền quản trị.

Quay lại tài khoản thường. Chạy `.\ds.exe start`. Caddy tạo CA cục bộ khi có dự án HTTPS. Để tin cậy CA, mở **Cài đặt → Tin cậy CA** hoặc chạy `.\ds.exe trust`. Xác nhận trên Windows nếu được hỏi. Lệnh sử dụng certutil cho tài khoản hiện tại. Chỉ thực hiện khi bạn kiểm soát thư mục data/caddy. Không gửi khóa CA cho người khác. Gỡ bằng `.\ds.exe untrust` trước khi xóa thư mục.

Giờ shop.localhost chạy PHP 8.4 và blog.test chạy PHP 8.3 trên hai cổng FastCGI riêng. Lệnh `.\ds.exe restart php-blog` chỉ khởi động lại PHP của blog. Sau khi dừng toàn bộ, có thể dùng `.\ds.exe php use shop 8.3.38` để đổi bản PHP của shop. Cấu hình thêm PHP trong config/php-shop.ini. DevStack tạo lại file trong run mỗi lần khởi động.

## MySQL

Trong **Kho gói**, cài MySQL rồi chọn phiên bản tại **Cài đặt**. Mặc định MySQL tắt. Dùng một phiên bản MySQL tại một thời điểm, mỗi phiên bản có dữ liệu riêng, không tự chuyển dữ liệu giữa chúng. Các lệnh dưới đây dùng phiên bản trong catalog.

```powershell
.\ds.exe stop
.\ds.exe install mysql@8.4.13.1
.\ds.exe mysql 8.4.13.1
.\ds.exe start
.\ds.exe logs mysql
```

Kết nối 127.0.0.1, cổng mặc định 3306. Mật khẩu root ngẫu nhiên được lưu ở data/mysql-8.4.13.1.password. Giữ riêng tệp này, thư mục run, data và cấu hình máy. Dùng tài khoản riêng cho ứng dụng. MySQL khởi tạo bằng --initialize và đặt mật khẩu khi khởi động lần đầu. DevStack dùng lệnh SQL SHUTDOWN khi dừng. Nếu không xác thực được, ứng dụng báo lỗi và để người dùng xử lý thay vì ép tắt cơ sở dữ liệu. Khi lỗi khởi tạo, giữ lại data và kiểm tra logs/mysql.log. Dùng `.\ds.exe mysql off` sau khi dừng để bỏ chọn MySQL.

## Cấu trúc và xử lý lỗi

- **www/tên/devstack.yaml** lưu name, domain, runtime, node, script, database, root, php, port và https. Tên trùng tên thư mục, dùng chữ thường ASCII, số và gạch ngang. Thư mục web cho phép public, web hoặc htdocs. Chỉ nạp dự án có devstack.yaml. Dùng **Tạo dự án** với tên thư mục hiện có để đăng ký.
- **config/settings.yaml** lưu cổng HTTP, HTTPS, DB và phiên bản Caddy, MySQL. Khi cổng bận, dừng dịch vụ đang giữ cổng hoặc đặt cổng khác ở Cài đặt. Chẩn đoán kiểm tra cấu hình, binary và cổng. Dùng `.\ds.exe --json status` cho tích hợp.
- **bin/loại/phiên-bản** chứa chương trình. Có thể đặt bản tương thích thủ công với cấu trúc php/8.4.29/php-cgi.exe, caddy/2.11.9/caddy.exe, mysql/8.4.13.1/bin/mysqld.exe. Dùng thư mục phiên bản được giải nén đầy đủ.
- **packages** lưu tệp tải về. Nếu cần ngoại tuyến, đặt tệp gốc theo tên php@8.4.29.zip, caddy@2.11.9.zip hoặc mysql@8.4.13.1.zip vào đây rồi cài như bình thường. Catalog được nhúng khi build. Với pnpm và Yarn dùng đuôi .tgz, Composer dùng .phar. Bản catalog.json cạnh exe dùng để tra URL và SHA-256. Khi nhà cung cấp thay đổi gói, bản không đúng SHA-256 sẽ bị từ chối. Không bỏ qua bước kiểm tra.
- **logs** lưu log dịch vụ. Nhật ký giao diện tự đọc tối đa 32 KiB cuối mỗi 2,2 giây. **data/history.db** là lịch sử SQLite. Nếu CLI không kết nối, xem daemon.log. Nếu giao diện không mở, kiểm tra WebView2 và desktop-error.log.
- Chỉ dùng mã nguồn tin cậy trên máy phát triển. Các tiến trình chạy với quyền tài khoản hiện tại, không có sandbox giữa các dự án. Không đưa thư mục cài đặt lên kho mã nguồn hoặc đồng bộ công khai. Không di chuyển khi daemon còn chạy. Nếu daemon bị kết thúc cưỡng bức, kiểm tra các tiến trình còn sót trước khi chạy lại.
- DevStack chưa hỗ trợ tự động chuyển dữ liệu từ Laragon hoặc điều phối Docker. Không trỏ MySQL vào dữ liệu Laragon đang sử dụng. Tạo bản sao lưu riêng trước khi dùng với dữ liệu quan trọng.

## Kiểm thử và build

- Đã biên dịch chéo hai exe Windows x64 từ Linux, kiểm tra TypeScript, Go vet cho Linux và Windows, chạy 44 nhóm kiểm thử Go gồm kiểm tra SHA-256 và giải nén 21 gói Windows. Giao diện được thử trong Chromium với cầu nối desktop mô phỏng.
- Đã thử trên Linux với PHP, Caddy, Nginx, Apache và Redis, gồm thêm dự án khi đang chạy, chuyển hướng theo đường dẫn, khởi động lại PHP sau khi tiến trình thoát, sao lưu và phục hồi giá trị Redis. Các phiên bản thử trên Linux có thể khác gói Windows. Chưa chạy trực tiếp trên Windows, chưa xác minh WebView2, ConPTY, Registry, máy chủ cơ sở dữ liệu Windows và chương trình ngoài như VS Code, HeidiSQL hoặc pgAdmin. Chưa thử kết nối từ thiết bị LAN khác.
- Dùng `.\Test-Services.ps1` ở thư mục bản chạy để kiểm tra HTTP qua Nginx và Apache, thêm dự án, sao lưu và phục hồi Redis trên Windows. Thêm `-WithDatabases` để kiểm tra thêm PostgreSQL, MariaDB và MongoDB. Bài thử tải nhiều gói, chạy trong thư mục tạm riêng và giữ lại nhật ký cùng dữ liệu. Kiểm tra dung lượng trống và các cổng trong script trước khi chạy.
- Trong thư mục bản chạy, dùng `.\Test-Terminal.ps1` để kiểm tra đăng ký và khôi phục trên hồ sơ giả lập biệt lập. Thêm `-WithNode` để tải hai phiên bản và thử đổi phiên bản. Dùng `.\Test-DevStack.ps1 -WithMySQL` để kiểm tra PHP, HTTP, TLS, ghi và đọc lại dữ liệu MySQL qua cả PHP và DevStack. Bài thử khởi động localhost và kiểm tra PHP trước khi tạo dự án. Cần curl.exe, Internet, cổng 18080, 18443, 9000, 9001, 9002 và 13306 còn trống. Các bài thử giữ thư mục tạm và log để chẩn đoán.
- Kiểm tra thủ công trên máy đích bằng cách đặt profile, mở tab mới ở cả hai ứng dụng, chạy ds env, chuyển dự án và chạy node -v. Thử khôi phục rồi mở thêm tab mới để so sánh. Kiểm tra khay hệ thống, bàn phím và kích thước cửa sổ terminal. Chỉ thử phục hồi SQL trên database thử nghiệm có thể bỏ đi.
- Trong mã nguồn, dùng Go 1.26.12, Node.js 22.12+ hoặc 24 và npm trên Windows x64. Chạy `.\build.ps1`. Script cài thư viện theo lockfile, kiểm tra TypeScript, build Vue, tạo tài nguyên Windows, chạy Go test và tạo cả hai exe trong release/DevStack. Không cần cài Wails CLI. Đặt DEVSTACK_ARCHIVES tới cache đủ 13 bộ cài để chạy thêm nhóm thử giải nén. Nếu thiếu biến này, go test bỏ qua riêng nhóm thử catalog.

- Để kiểm tra mật khẩu trống chỉ trong thư mục tạm, chạy `.\Test-DevStack.ps1 -WithMySQL -TestEmptyLocalPassword` trên máy thử riêng. Bài thử tắt mật khẩu root tạm thời rồi tạo lại mật khẩu. Các mẫu tải từ Internet phụ thuộc kho gói và môi trường Windows, chưa thử toàn bộ trên máy đích.

## Phát hành trên GitHub

Đổi `VERSION` ở thư mục gốc thành phiên bản cao hơn, ví dụ `1.0.2-beta`, `1.0.2-rc.1` hoặc `1.0.2`, rồi đẩy thay đổi lên `main`. Không thêm chữ `v` và không cần tạo tag. Khi chạy `build.ps1`, script đồng bộ phiên bản trong mã nguồn, giao diện, manifest và tiêu đề README. Có thể chạy riêng `./scripts/Sync-Version.ps1` trước khi commit để lưu các thay đổi này.

Sau khi kiểm thử và build thành công, GitHub Actions tự tạo tag trỏ đến commit đã build và đưa ZIP portable và bộ cài Windows x64 (Inno Setup 6) cùng mã SHA-256 từng tệp lên Releases. Phiên bản có hậu tố như `-beta` là Pre-release. Phiên bản bằng hoặc thấp hơn bản đã phát hành được bỏ qua. Các nhánh khác chỉ tạo bản build. Nếu bước phát hành lỗi, có thể chạy lại trong Actions trên `main`.

## Bản đồ mã nguồn

| Thành phần | Vị trí |
| --- | --- |
| CLI | cmd/ds |
| Tiến trình quản lý, IPC và SQLite | internal/stack/daemon.go, engine.go |
| PHP, MySQL, Caddy | internal/stack/services.go, local.go, localhost.php |
| YAML, project, hosts | internal/stack/config.go |
| Gói và mã băm | internal/stack/packages.go, catalog.json |
| Wails, khay hệ thống | main_windows.go |
| Vue 3, TypeScript, Tailwind | frontend/src |
| Kiểm thử | internal/stack/stack_test.go, scripts/Test-DevStack.ps1 |
| Hồ sơ terminal, PATH và chọn phiên bản | internal/stack/profiles.go, integration_windows.go, runtime.go |
| ConPTY, cầu nối MySQL | workspace_windows.go |
| Trình quản lý dữ liệu | internal/stack/database.go và frontend/src/Databases.vue |
