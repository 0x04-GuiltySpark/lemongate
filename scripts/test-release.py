import os, pathlib, subprocess, tempfile
root = pathlib.Path(__file__).resolve().parent.parent
workflow = (root/'.github/workflows/release.yml').read_text()
step = workflow.split('      - name: Fetch release source\n', 1)[1].split('      - name:', 1)[0]
script = '\n'.join(line[10:] for line in step.split('        run: |\n', 1)[1].splitlines())

with tempfile.TemporaryDirectory(prefix='lemongate-release-guard-') as temp:
    temp=pathlib.Path(temp)
    version_file=temp/'VERSION'
    for value,ok in [('v0.10.0\n',True),('v2.0.1\n',True),('v01.0.0\n',False),('v1.2.3\nextra',False),('$(false)',False),('',False),('v1.2.3-beta',False)]:
        version_file.write_text(value)
        result=subprocess.run(['bash',str(root/'scripts/check-version.sh'),str(version_file)],capture_output=True,text=True)
        assert (result.returncode==0)==ok,value
    print('PASS version format')
    repo=temp/'origin';repo.mkdir()
    def git(*args): return subprocess.check_output(['git','-C',str(repo),*args],text=True,stderr=subprocess.DEVNULL).strip()
    git('init','-b','master');git('config','user.name','Fixture');git('config','user.email','fixture@example.invalid')
    (repo/'scripts').mkdir();(repo/'scripts/check-version.sh').write_bytes((root/'scripts/check-version.sh').read_bytes())
    def commit(value):
        (repo/'VERSION').write_text(value+'\n');git('add','.');git('commit','-m','Fixture '+value);return git('rev-parse','HEAD')
    first=commit('v0.9.1');git('tag','v0.9.1')
    nextsha=commit('v0.10.0')
    # Only replace the network source with the owned local fixture. All version
    # checks and Git operations are the actual workflow step.
    adapted=script.replace('"https://github.com/${GITHUB_REPOSITORY}.git"',str(repo))
    def check(name,sha,ok,tag_exists=None):
        run=temp/name;run.mkdir();envfile=run/'env';envfile.touch()
        result=subprocess.run(['bash','-c',adapted],cwd=run,env={**os.environ,'GITHUB_SHA':sha,'GITHUB_ENV':str(envfile),'GITHUB_REPOSITORY':'fixture/repo'},capture_output=True,text=True)
        assert (result.returncode==0)==ok,(name,result.stderr)
        if tag_exists is not None: assert f'TAG_EXISTS={str(tag_exists).lower()}' in envfile.read_text(),name
        print('PASS',name)
    check('new-version',nextsha,True,False)
    git('tag','v0.10.0',nextsha)
    check('retry-same-tagged-commit',nextsha,True,True)
    collision=commit('v0.10.0\n')
    check('tag-collision',collision,False)
    downgrade=commit('v0.9.0')
    check('downgrade',downgrade,False)
