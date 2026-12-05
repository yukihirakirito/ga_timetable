# Việc còn lại và cách chia phiên

Bản chốt 2026-12-05, thay bản dự thảo "6 phiên" (đã bỏ: ba trong sáu luồng của nó không còn tồn tại).
Luật làm song song nhiều phiên nằm ở [CLAUDE.md](../CLAUDE.md) mục "Làm song song (git worktree)" —
file này chỉ nói **còn việc gì** và **ai nên nhận**.

## Vừa xong (phiên điều phối, 2026-12-05)

- **`.gitattributes`** buộc LF cho working tree. Trước đó `gofmt -l` tố 20 file ngay sau mỗi lần merge
  (`git ls-files --eol` cho thấy `i/lf w/crlf`) trong khi nội dung không sai. Mọi worktree nên chạy lại
  `git merge main` rồi kiểm `gofmt -l` sạch.
- **`tools/datagen`: phủ chương trình đào tạo.** Mỗi môn trong chương trình giờ có ≥2 giảng viên dạy được
  (small 43 môn, medium 99, large 159 — không còn môn nào thiếu). Trước đó 5 môn ở kỳ 3/4/5 không ai dạy,
  nên trên **máy mới** việc chép lớp sang kỳ sau rồi sinh lớp-môn sẽ làm snapshot báo lỗi ngữ nghĩa và
  không tạo được run; test không bắt được vì test tự dựng dữ liệu riêng.
  Cách làm giữ nguyên mọi số đo: bước phủ dùng bộ số ngẫu nhiên riêng (như bước sinh sinh viên) nên không
  xê dịch phòng/giảng viên đã sinh, và chỉ thêm `lecturer_subjects` của môn **ngoài** học kỳ được sinh ra.
  Bộ sinh cũng đã lọc giảng viên trong snapshot giống `ListSnapshotLecturers` bên Go. Kết quả:
  **cả ba `*.snapshot.json` không đổi một byte**, `db/seeds/*.sql` chỉ thêm 18 dòng.
- Phụ: `tools/datagen` ghi file bằng LF và không còn chết vì `UnicodeEncodeError` khi in báo cáo trên
  console Windows (`sys.stdout.reconfigure`). Lỗi cùng loại trong `solver/` (worker, CLI) **chưa sửa**.

## Luồng 1 — G6 còn lại (mốc cuối, quan trọng nhất)

Worktree `g6` đã có. **Một phiên làm hết**, không tách: bốn màn hình dùng chung một tầng "lấy buổi học
của một đối tượng trong một tuần" và gần như chắc chắn chung một template lưới 6×12; tách ra là hai phiên
tranh nhau một file. Phần đáng tách (kiểm tra trùng bằng SQL) đã xong và đã merge.

Thứ tự và nghiệm thu:

1. **Lưới một đối tượng** — Thứ 2–7 × tiết 1–12, chọn tuần mẫu hoặc tuần 1–15, theo lớp / sinh viên /
   giảng viên / phòng / môn. Nghiệm thu: lịch một lớp trên giao diện khớp truy vấn SQL viết tay trên
   cùng run.
2. **Bảng tổng** — mỗi hàng một đối tượng, 6 ngày × 12 tiết, tô màu theo môn, ô trùng tô đỏ. Nghiệm thu:
   trên run 34 và 36 không có ô đỏ nào (cả hai đã 0 vi phạm cứng), và cố tình sửa một buổi thành trùng
   thì phải thấy đỏ.
3. **So sánh 2–4 đối tượng** — cạnh nhau hoặc chồng lên, tô đỏ tiết trùng, hiện tiết cùng rảnh.
4. **Công bố run** — `semesters.published_run_id`. Hiện cả hai học kỳ còn NULL. Chỉ cho công bố run
   `DONE`; đổi run đã công bố phải nói rõ hệ quả.

Dữ liệu có sẵn trên DB `timetable`: học kỳ 1 (76 lớp, 444 lớp-môn, run 34) và học kỳ 2 Spring 2027
(64 lớp, 373 lớp-môn, run 36, nghỉ Tết tuần 2–3). Dùng học kỳ 1 để thử, như CLAUDE.md đã dặn.

## Luồng 2 — G7 đóng gói

`admin/Dockerfile`, `solver/Dockerfile`, bổ sung `docker-compose.yml` cho cả hệ thống (hiện chỉ có `db`,
`migrate`, `sqlc`), `.github/workflows/ci.yml` chạy `go test` + `pytest` với Postgres service container,
README có ảnh (hiện 0 ảnh).

**Chưa bắt đầu được:** 21 commit vẫn chưa push, remote còn HTTPS và repo chưa có `core.sshCommand`, nên
GitHub Actions không có chỗ chạy. Ảnh README cũng nên chụp sau luồng 1 (màn hình lịch là thứ đáng chụp).

## Luồng 3 — M6 thực nghiệm (đang hoãn)

So sánh GA với tìm kiếm cục bộ lặp nhiều lần **trong cùng ngân sách thời gian**, ablation (bỏ tìm kiếm
cục bộ, bỏ `walk_prob`), đường hội tụ, biểu đồ. Chạy hoàn toàn trong `solver/` + `docs/`, không đụng Go,
nên song song được với bất cứ luồng nào. Kèm theo thì sửa luôn lỗi Unicode của worker/CLI trên Windows.

Chỉ chạy khi chủ repo bật lại. Lý do nên bật: repo hiện không có một biểu đồ nào và câu "GA có hơn
baseline trong cùng thời gian không" chưa được trả lời ở đâu trong repo, trong khi CLAUDE.md nói trọng tâm
của repo là giải thuật.

## Việc chỉ chủ repo làm được

- Thêm `~/.ssh/id_ed25519.pub` vào tài khoản `yukihirakirito`, rồi đổi remote sang SSH và push 21 commit.
  Hiện toàn bộ G1–G6 bước 1 chỉ nằm trên ổ D của một máy.
- Đóng hai phiên đang mở ở `D:\project\ga_timetable-g5` để xoá worktree đó (G5 đã merge xong;
  `git worktree remove` báo *Permission denied* vì Windows khoá thư mục đang là chỗ làm việc của chúng).
