export interface Database {
  id: string;
  name: string;
  type: 'mysql' | 'postgresql';
  host: string;
  port: number;
  username: string;
  status: 'connected' | 'disconnected' | 'error';
  lastBackup?: Date;
  backupCount: number;
  size: string;
  createdAt: Date;
}

export interface Backup {
  id: string;
  databaseId: string;
  databaseName: string;
  version: string;
  size: string;
  status: 'success' | 'failed' | 'in_progress';
  createdAt: Date;
  duration: number;
  type: 'manual' | 'scheduled';
}

export interface BackupSchedule {
  id: string;
  databaseId: string;
  databaseName: string;
  cronExpression: string;
  enabled: boolean;
  nextRun?: Date;
  lastRun?: Date;
}

export interface Alert {
  id: string;
  type: 'error' | 'warning' | 'success' | 'info';
  title: string;
  message: string;
  databaseName?: string;
  timestamp: Date;
  read: boolean;
}

export interface DashboardStats {
  totalDatabases: number;
  totalBackups: number;
  successRate: number;
  totalSize: string;
  recentBackups: Backup[];
  recentAlerts: Alert[];
}


export interface User {
  id: string;
  email: string;
  name: string;
  createdAt: string;
}

/**
 * Forme « brute » renvoyée par l'API en JSON : les dates arrivent en chaînes
 * ISO (ou null) et sont converties en Date dans les pages.
 */
export type Wire<T> = {
  [K in keyof T]: T[K] extends Date
    ? string
    : T[K] extends Date | undefined
      ? string | null | undefined
      : T[K];
};

/** Données envoyées pour créer ou modifier une base. */
export interface DatabaseInput {
  name: string;
  type: 'mysql' | 'postgresql';
  host: string;
  port: number;
  username: string;
  password: string;
  database: string;
}

export interface ScheduleInput {
  databaseId: string;
  cronExpression: string;
  enabled: boolean;
}
