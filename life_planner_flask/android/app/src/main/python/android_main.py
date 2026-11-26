"""Entry point called from Kotlin. Starts the Flask site on 127.0.0.1 inside the app and returns its port."""
import os
import sys
import threading


def start(data_dir: str, preferred_port: int) -> int:
    import planner                                   # the extracted copy of the site (see sync_python script)
    sys.path.insert(0, os.path.dirname(planner.__file__))
    os.environ["PLANNER_DATA_DIR"] = data_dir        # app-private storage: database, avatars, secret key
    os.environ["PLANNER_AUTOCREATE"] = "0"

    import app as site
    from werkzeug.serving import make_server

    flask_app = site.create_app()                    # applies pending database migrations
    try:
        server = make_server("127.0.0.1", preferred_port, flask_app, threaded=True)
    except OSError:                                  # port taken: let the OS choose (cookies reset, login needed again)
        server = make_server("127.0.0.1", 0, flask_app, threaded=True)
    threading.Thread(target=server.serve_forever, name="flask", daemon=True).start()
    return server.server_port
