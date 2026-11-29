CREATE TABLE IF NOT EXISTS tasks (
  task_id UUID DEFAULT gen_random_uuid() PRIMARY KEY,
  course_id UUID NOT NULL REFERENCES courses(course_id) ON DELETE CASCADE,
  lesson_id UUID NOT NULL REFERENCES lessons(lesson_id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  content TEXT NOT NULL,
  created_at TIMESTAMP NOT NULL DEFAULT NOW(),
  FOREIGN KEY (lesson_id, course_id) REFERENCES lessons(lesson_id, course_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS tasks_lesson_id_idx ON tasks(lesson_id);
CREATE INDEX IF NOT EXISTS tasks_course_id_idx ON tasks(course_id);

CREATE TABLE IF NOT EXISTS task_submissions (
  completed BOOLEAN NOT NULL DEFAULT FALSE,
  student_id UUID NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
  task_id UUID NOT NULL REFERENCES tasks(task_id) ON DELETE CASCADE,
  PRIMARY KEY (student_id, task_id)
);
