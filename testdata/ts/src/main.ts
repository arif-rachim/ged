import { getUserById, UserService } from "./user";

const service = new UserService();
console.log(getUserById(42), service.findAll());
