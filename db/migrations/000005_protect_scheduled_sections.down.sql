BEGIN;

ALTER TABLE section_assignments
    DROP CONSTRAINT section_assignments_section_id_fkey,
    ADD  CONSTRAINT section_assignments_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE CASCADE;

ALTER TABLE template_sessions
    DROP CONSTRAINT template_sessions_section_id_fkey,
    ADD  CONSTRAINT template_sessions_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE CASCADE;

ALTER TABLE calendar_sessions
    DROP CONSTRAINT calendar_sessions_section_id_fkey,
    ADD  CONSTRAINT calendar_sessions_section_id_fkey
         FOREIGN KEY (section_id) REFERENCES course_sections (id) ON DELETE CASCADE;

COMMIT;
