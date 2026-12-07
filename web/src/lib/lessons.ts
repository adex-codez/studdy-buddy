export const lessonFrequencies = [
  'daily',
  'weekdays',
  'weekly',
  'biweekly',
] as const;

export type LessonFrequency = (typeof lessonFrequencies)[number];

export type LessonAccent = 'growth' | 'amber' | 'cobalt' | 'plum' | 'clay';

export type Lesson = {
  id: string;
  name: string;
  frequency: LessonFrequency;
  completedSessions: number;
  totalSessions: number;
  accent: LessonAccent;
};

export const frequencyLabels: Record<LessonFrequency, string> = {
  daily: 'Daily',
  weekdays: 'Weekdays',
  weekly: 'Weekly',
  biweekly: 'Every 2 weeks',
};

export const lessonAccents: Record<LessonAccent, string> = {
  growth: 'bg-accent-growth',
  amber: 'bg-accent-amber',
  cobalt: 'bg-accent-cobalt',
  plum: 'bg-accent-plum',
  clay: 'bg-accent-clay',
};

export const lessonAccentOrder: LessonAccent[] = [
  'growth',
  'cobalt',
  'amber',
  'plum',
  'clay',
];

export function lessonProgress(lesson: Lesson): number {
  if (lesson.totalSessions <= 0) {
    return 0;
  }

  const ratio = lesson.completedSessions / lesson.totalSessions;

  return Math.min(100, Math.max(0, Math.round(ratio * 100)));
}

export function averageProgress(lessons: readonly Lesson[]): number {
  if (lessons.length === 0) {
    return 0;
  }

  const total = lessons.reduce((sum, lesson) => sum + lessonProgress(lesson), 0);

  return Math.round(total / lessons.length);
}

export const demoLessons: Lesson[] = [
  {
    id: 'spanish-vocabulary',
    name: 'Spanish Vocabulary',
    frequency: 'daily',
    completedSessions: 18,
    totalSessions: 30,
    accent: 'growth',
  },
  {
    id: 'calculus-ii',
    name: 'Calculus II',
    frequency: 'weekdays',
    completedSessions: 7,
    totalSessions: 24,
    accent: 'cobalt',
  },
  {
    id: 'guitar-fundamentals',
    name: 'Guitar Fundamentals',
    frequency: 'weekly',
    completedSessions: 3,
    totalSessions: 12,
    accent: 'amber',
  },
  {
    id: 'world-history',
    name: 'World History',
    frequency: 'weekly',
    completedSessions: 9,
    totalSessions: 10,
    accent: 'plum',
  },
  {
    id: 'organic-chemistry',
    name: 'Organic Chemistry',
    frequency: 'daily',
    completedSessions: 1,
    totalSessions: 40,
    accent: 'clay',
  },
  {
    id: 'essay-writing',
    name: 'Essay Writing',
    frequency: 'biweekly',
    completedSessions: 6,
    totalSessions: 8,
    accent: 'growth',
  },
];
