import type {
  Alert,
  Backup,
  BackupSchedule,
  Database,
  DatabaseInput,
  ScheduleInput,
  User,
  Wire,
} from '../types';

type AuthResponse = { token: string; user: User };

const API_BASE_URL =import.meta.env.VITE_API_URL || 'http://localhost:8081/api';

// Auth Token Management
export const authToken = {
  get: () => localStorage.getItem('auth_token'),
  set: (token: string) => localStorage.setItem('auth_token', token),
  remove: () => localStorage.removeItem('auth_token'),
};

/** Message lisible d'une erreur d'API, à afficher à l'utilisateur. */
export function getErrorMessage(error: unknown, fallback = 'Erreur inconnue'): string {
  if (error instanceof Error && error.message) {
    return error.message.replace(/^API Error: /, '');
  }
  return fallback;
}

async function fetchAPI<T>(endpoint: string, options?: RequestInit): Promise<T> {
  const token = authToken.get();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options?.headers as Record<string, string> || {}),
  };

  if (token) {
    headers['Authorization'] = `Bearer ${token}`;
  }

  // `headers` en dernier : sinon un appel qui passe ses propres headers
  // écraserait le token d'authentification.
  const response = await fetch(`${API_BASE_URL}${endpoint}`, {
    ...options,
    headers,
  });

  if (!response.ok) {
    let errorMessage = response.statusText;
    try {
      const errorData = await response.json();
      if (errorData.error) {
        errorMessage = errorData.error;
      }
    } catch {
      // Réponse d'erreur sans JSON : on garde le statusText.
    }
    throw new Error(`API Error: ${errorMessage}`);
  }

  if (response.status === 204 || response.status === 201) {
    const contentType = response.headers.get('content-type');
    if (!contentType || !contentType.includes('application/json')) {
      return {} as T;
    }
  }

  const text = await response.text();
  if (!text) {
    return {} as T;
  }

  try {
    return JSON.parse(text);
  } catch {
    return {} as T;
  }
}

export const api = {
  auth: {
    register: (data: { email: string; password: string; name: string }) =>
      fetchAPI<AuthResponse>('/auth/register', {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    login: (data: { email: string; password: string }) =>
      fetchAPI<AuthResponse>('/auth/login', {
        method: 'POST',
        body: JSON.stringify(data),
      }),
    getCurrentUser: () => fetchAPI<User>('/auth/me'),
    updateProfile: (data: { name: string; email: string }) =>
      fetchAPI<User>('/auth/profile', {
        method: 'PUT',
        body: JSON.stringify(data),
      }),
    changePassword: (data: { currentPassword: string; newPassword: string }) =>
      fetchAPI<{ message: string }>('/auth/password', {
        method: 'PUT',
        body: JSON.stringify(data),
      }),
    logout: () => {
      authToken.remove();
    },
  },

  databases: {
    getAll: () => fetchAPI<Wire<Database>[]>('/databases'),
    getById: (id: string) => fetchAPI<Wire<Database>>(`/databases/${id}`),
    create: (data: DatabaseInput) => fetchAPI<Wire<Database>>('/databases', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: string, data: DatabaseInput) => fetchAPI<Wire<Database>>(`/databases/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: string) => fetchAPI<void>(`/databases/${id}`, {
      method: 'DELETE',
    }),
  },

  schedules: {
    getAll: () => fetchAPI<Wire<BackupSchedule>[]>('/schedules'),
    getById: (id: string) => fetchAPI<Wire<BackupSchedule>>(`/schedules/${id}`),
    create: (data: ScheduleInput) => fetchAPI<Wire<BackupSchedule>>('/schedules', {
      method: 'POST',
      body: JSON.stringify(data),
    }),
    update: (id: string, data: ScheduleInput) => fetchAPI<Wire<BackupSchedule>>(`/schedules/${id}`, {
      method: 'PUT',
      body: JSON.stringify(data),
    }),
    delete: (id: string) => fetchAPI<void>(`/schedules/${id}`, {
      method: 'DELETE',
    }),
    execute: (id: string) => fetchAPI<Wire<Backup>>(`/schedules/${id}/execute`, {
      method: 'POST',
    }),
  },

  backups: {
    getAll: (databaseId?: string) => {
      const params = databaseId ? `?databaseId=${databaseId}` : '';
      return fetchAPI<Wire<Backup>[]>(`/backups${params}`);
    },
    getById: (id: string) => fetchAPI<Wire<Backup>>(`/backups/${id}`),
    createManual: (databaseId: string) => fetchAPI<Wire<Backup>>('/backups/manual', {
      method: 'POST',
      body: JSON.stringify({ databaseId }),
    }),
  },

  alerts: {
    getAll: () => fetchAPI<Wire<Alert>[]>('/alerts'),
    markAsRead: (id: string) => fetchAPI<Wire<Alert>>(`/alerts/${id}/read`, {
      method: 'PUT',
    }),
    markAllAsRead: () => fetchAPI<{ message: string }>('/alerts/mark-all-read', {
      method: 'POST',
    }),
    getUnreadCount: () => fetchAPI<{ count: number }>('/alerts/unread-count'),
  },
};

