import runpy
import sys

# Only packaged application modules can be imported from outside site-packages.
sys.path.insert(0, "/app")
runpy.run_module("whole_session", run_name="__main__")
