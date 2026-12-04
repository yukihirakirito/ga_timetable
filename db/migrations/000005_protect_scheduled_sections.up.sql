-- Chặn xoá lớp-môn đã nằm trong một lần chạy lịch.
--
-- Ba bảng kết quả đang trỏ tới course_sections bằng ON DELETE CASCADE, nên xoá một lớp-môn sẽ âm thầm
-- xoá phần lịch tương ứng của mọi run đã chạy xong, không có lỗi nào để báo cho người dùng. RESTRICT
-- biến chuyện đó thành lỗi khoá ngoại và internal/dberr dịch thành câu dễ hiểu.
--
-- Xoá cả học kỳ vẫn được: các cascade của một câu DELETE chạy thành trigger sau câu lệnh, nên
-- semesters -> schedule_runs đã dọn ba bảng kết quả trước khi lượt kiểm tra của RESTRICT tới.
--
-- extra_enrollments giữ CASCADE: học thêm là dữ liệu đầu vào chứ không phải kết quả, mất theo lớp-môn
-- là đúng; trang xác nhận xoá có nhiệm vụ hiện trước số dòng sẽ mất.
BEGIN;

ALTER TABLE section_assignments
    DROP CONSTRAINT section_assignments_section_id_fkey,
    ADD  CONSTRAINT section_assignments_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE RESTRICT;

ALTER TABLE template_sessions
    DROP CONSTRAINT template_sessions_section_id_fkey,
    ADD  CONSTRAINT template_sessions_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE RESTRICT;

ALTER TABLE calendar_sessions
    DROP CONSTRAINT calendar_sessions_section_id_fkey,
    ADD  CONSTRAINT calendar_sessions_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE RESTRICT;

COMMIT;
