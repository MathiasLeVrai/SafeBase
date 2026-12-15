import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, authToken, getErrorMessage } from './api';

// Faux localStorage : les tests tournent dans Node, sans navigateur.
function createStorage() {
  const store = new Map<string, string>();
  return {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
    clear: () => store.clear(),
  };
}

function jsonResponse(status: number, body: unknown) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.stubGlobal('localStorage', createStorage());
  fetchMock = vi.fn();
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('getErrorMessage', () => {
  it("retire le préfixe technique « API Error: »", () => {
    expect(getErrorMessage(new Error('API Error: Connexion impossible'))).toBe('Connexion impossible');
  });

  it("garde un message d'erreur classique", () => {
    expect(getErrorMessage(new Error('Réseau coupé'))).toBe('Réseau coupé');
  });

  it("utilise le message par défaut si l'erreur n'est pas une Error", () => {
    expect(getErrorMessage('oups', 'Par défaut')).toBe('Par défaut');
    expect(getErrorMessage(undefined)).toBe('Erreur inconnue');
  });
});

describe('authToken', () => {
  it('stocke, lit et supprime le token', () => {
    expect(authToken.get()).toBeNull();
    authToken.set('abc');
    expect(authToken.get()).toBe('abc');
    authToken.remove();
    expect(authToken.get()).toBeNull();
  });
});

describe('fetchAPI (via api.*)', () => {
  it("envoie le token JWT dans l'en-tête Authorization", async () => {
    authToken.set('mon-token');
    fetchMock.mockResolvedValue(jsonResponse(200, []));

    await api.databases.getAll();

    const [, options] = fetchMock.mock.calls[0];
    expect(options.headers.Authorization).toBe('Bearer mon-token');
    expect(options.headers['Content-Type']).toBe('application/json');
  });

  it("n'envoie pas d'en-tête Authorization sans token", async () => {
    fetchMock.mockResolvedValue(jsonResponse(200, []));
    await api.databases.getAll();
    const [, options] = fetchMock.mock.calls[0];
    expect(options.headers.Authorization).toBeUndefined();
  });

  it('garde le token même quand la requête a une méthode et un body', async () => {
    authToken.set('mon-token');
    fetchMock.mockResolvedValue(jsonResponse(201, { id: '1' }));

    await api.backups.createManual('db-1');

    const [url, options] = fetchMock.mock.calls[0];
    expect(url).toMatch(/\/backups\/manual$/);
    expect(options.method).toBe('POST');
    expect(JSON.parse(options.body)).toEqual({ databaseId: 'db-1' });
    expect(options.headers.Authorization).toBe('Bearer mon-token');
  });

  it("remonte le message d'erreur renvoyé par le backend", async () => {
    fetchMock.mockResolvedValue(
      jsonResponse(400, { error: 'Connexion impossible : aucun serveur ne répond sur mysql:3307' }),
    );

    const promise = api.databases.create({
      name: 'base_dev', type: 'mysql', host: 'mysql', port: 3307,
      username: 'UserTest', password: 'x', database: 'baseDev',
    });

    await expect(promise).rejects.toThrow('aucun serveur ne répond sur mysql:3307');
  });

  it("utilise le statusText quand l'erreur n'est pas du JSON", async () => {
    fetchMock.mockResolvedValue(new Response('<html>502</html>', { status: 502, statusText: 'Bad Gateway' }));
    await expect(api.databases.getAll()).rejects.toThrow('Bad Gateway');
  });

  it('renvoie un objet vide pour une réponse 204', async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 204 }));
    await expect(api.databases.delete('1')).resolves.toEqual({});
  });
});
