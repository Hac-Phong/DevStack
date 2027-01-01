package stack

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

func dnsResult(domain string, ips []net.IP, err error) Check {
	row := Check{Kind: "domain", Code: "dns", Status: "warning", Detail: domain + " chưa trỏ về 127.0.0.1. Chọn Dự án → Đồng bộ hosts."}
	if err != nil || len(ips) == 0 {
		return row
	}
	for _, ip := range ips {
		if !ip.Equal(net.IPv4(127, 0, 0, 1)) {
			row.Status = "error"
			row.Detail = fmt.Sprintf("%s trỏ tới %s. Kiểm tra hosts và DNS.", domain, ip)
			return row
		}
	}
	row.Status = "ok"
	row.Detail = domain + " → 127.0.0.1"
	return row
}

// Probe TLS on loopback only, even when the system resolver points elsewhere.
func tlsResult(ctx context.Context, domain string, port int) Check {
	row := Check{Kind: "tls", Code: "tls", Status: "warning", Detail: domain + " chưa kết nối được HTTPS. Kiểm tra Caddy và cổng HTTPS."}
	d := tls.Dialer{Config: &tls.Config{ServerName: domain, MinVersion: tls.VersionTLS12}}
	conn, err := d.DialContext(ctx, "tcp", addr(port))
	var unknown x509.UnknownAuthorityError
	if err == nil {
		conn.Close()
		row.Status = "ok"
		row.Detail = domain + " có chứng chỉ HTTPS hợp lệ."
	} else if errors.As(err, &unknown) {
		row.Code = "untrusted"
		row.Detail = domain + " chưa được tin cậy. Trong Cài đặt → HTTPS cục bộ, chỉ tin cậy CA nếu bạn kiểm soát máy chủ này."
	} else if strings.Contains(err.Error(), "certificate") {
		row.Detail = domain + " có lỗi chứng chỉ. Kiểm tra tên miền, thời hạn và CA của Caddy."
	}
	return row
}

func (e *Engine) domainChecks(parent context.Context, c Config) []Check {
	ctx, cancel := context.WithTimeout(parent, 6*time.Second)
	defer cancel()
	var out []Check
	if pending, err := hostsDelta(hostsPath(), c); err != nil {
		out = append(out, Check{Kind: "domain", Code: "hosts", Status: "warning", Detail: err.Error()})
	} else if pending {
		out = append(out, Check{Kind: "domain", Code: "hosts", Status: "warning", Detail: "Khối DevStack trong hosts chưa khớp. Mở Dự án để đồng bộ."})
	}
	links, _ := linkedProjects(e.home)
	for _, p := range links {
		if missingLink(p) {
			out = append(out, Check{Kind: "domain", Code: "link", Status: "warning", Detail: p.Domain + " thiếu thư mục hoặc điểm khởi chạy. Kiểm tra đường dẫn hoặc dùng ds unlink " + p.Name})
		}
	}
	for _, p := range c.Projects {
		if ctx.Err() != nil {
			out = append(out, Check{Kind: "domain", Status: "warning", Code: "timeout", Detail: "Hết thời gian kiểm tra tên miền. Thử lại."})
			break
		}
		if !strings.HasSuffix(p.Domain, ".localhost") {
			probe, done := context.WithTimeout(ctx, 1500*time.Millisecond)
			ips, err := net.DefaultResolver.LookupIP(probe, "ip", p.Domain)
			done()
			out = append(out, dnsResult(p.Domain, ips, err))
		}
		if p.HTTPS && e.running["caddy"] != nil {
			probe, done := context.WithTimeout(ctx, 2*time.Second)
			out = append(out, tlsResult(probe, p.Domain, c.HTTPS))
			done()
		}
	}
	return out
}
