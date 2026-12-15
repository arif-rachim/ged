export interface User {
  id: number;
  name: string;
}

export function getUserById(id: number): User {
  return { id, name: "user" + id };
}

export class UserService {
  findAll(): User[] {
    return [getUserById(1), getUserById(2)];
  }
}

export const DEFAULT_USER = getUserById(0);
