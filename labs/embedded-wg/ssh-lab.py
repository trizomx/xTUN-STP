"""Local SSH fixture, limited to the ephemeral xtund SS port."""
import asyncio, asyncssh, os, pathlib, secrets, sys

async def main():
    root = pathlib.Path(sys.argv[1])
    password = secrets.token_urlsafe(24)
    key = asyncssh.generate_private_key('ssh-ed25519')

    class Fixture(asyncssh.SSHServer):
        def password_auth_supported(self):
            return True
        def validate_password(self, user, value):
            return user == 'lab' and value == password
        def connection_requested(self, host, port, *args):
            return host == '127.0.0.1' and (root / ('port-' + str(port))).is_file()

    async with await asyncssh.create_server(Fixture, '127.0.0.1', 0, server_host_keys=[key]) as server:
        (root / 'login').write_text(f'{server.get_port()} {password}')
        (root / 'hostkey').write_bytes(key.export_public_key())
        await server.wait_closed()

asyncio.run(main())
