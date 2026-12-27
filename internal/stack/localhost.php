<!doctype html>
<html lang="vi">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>DevStack · localhost</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f0f6f5;color:#142f35;font:16px/1.6 "Segoe UI",system-ui,sans-serif}main{max-width:900px;margin:0 auto;padding:8vh 24px}header,.card,footer{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}
header{font-size:20px;font-weight:650}small,footer{font-size:13px;color:#536c72;font-weight:500}header b{background:#124e46;color:#92f7d4;border-radius:10px;padding:5px 10px;margin-right:9px}
section{border-radius:20px;background:#113e3b;color:white;padding:clamp(22px,5vw,46px);margin:28px 0 18px;position:relative;overflow:hidden}
section div{color:#94f4cf;font-size:13px;font-weight:600;letter-spacing:1.5px}h1{font-size:clamp(30px,6vw,56px);line-height:1.18;letter-spacing:-1.5px;margin:14px 0}p{margin:0;color:#c4dfda}
.card{padding:20px;background:white;border-radius:14px;border:1px solid #dae7e5}
.card div{flex:1;min-width:140px}strong,small{display:block}strong{font-size:19px}code{font:0.95em Consolas,monospace;color:#00705e}
footer{margin:24px 4px}a{color:#056958;text-decoration:none;font-weight:600}
</style>
</head>
<body>
<main>
<header><span><b>DS</b> DevStack</span><small>localhost &nbsp; / &nbsp; 0.9.3</small></header>
<section><div>● &nbsp; PHP FASTCGI &nbsp; / &nbsp; CADDY</div>
<h1>Localhost đã sẵn sàng</h1><p>Bạn có thể chạy PHP ngay trong thư mục www.</p></section>
<div class="card">
<div><small>Phiên bản PHP</small><strong><?php echo PHP_VERSION; ?></strong></div>
<div><small>Máy chủ web</small><strong>Caddy {{.Caddy}}</strong></div>
<div><small>MySQL · cổng cấu hình</small><strong>{{if .MySQL}}127.0.0.1:{{.DBPort}}{{else}}Đã tắt{{end}}</strong></div>
</div>
<footer><span>Tạo <code>www/hello.php</code> rồi mở <a href="/hello.php">/hello.php</a> để thử.</span><span>{{len .Projects}} dự án</span></footer>
</main>
</body>
</html>
