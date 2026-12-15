MAX_USERS = 10


def get_user_by_id(user_id: int) -> dict:
    return {"id": user_id}


class UserService:
    def find_all(self) -> list:
        return [get_user_by_id(i) for i in range(MAX_USERS)]
