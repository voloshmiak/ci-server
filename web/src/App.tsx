import { BrowserRouter, Link, NavLink, Route, Routes, useParams } from 'react-router-dom'
import { BrandMark } from './components/Marks'
import { Build } from './pages/Build'
import { Dashboard } from './pages/Dashboard'
import { NewProject } from './pages/NewProject'
import { Project } from './pages/Project'

function BuildRoute() {
  const { id } = useParams()
  return <Build key={id} />
}

function ProjectRoute() {
  const { id } = useParams()
  return <Project key={id} />
}

export function App() {
  return (
    <BrowserRouter>
      <header className="topbar">
        <div className="frame">
          <Link to="/" className="brand">
            <BrandMark />
            Flocci
          </Link>
          <nav className="nav-links">
            <NavLink to="/" end className="nav-link">
              Projects
            </NavLink>
          </nav>
          <div className="nav-actions">
            <Link className="button primary compact" to="/projects/new">
              New project
            </Link>
          </div>
        </div>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/projects/new" element={<NewProject />} />
          <Route path="/projects/:id" element={<ProjectRoute />} />
          <Route path="/builds/:id" element={<BuildRoute />} />
          <Route
            path="*"
            element={
              <div className="page frame">
                <div className="page-head">
                  <h1>Page not found</h1>
                </div>
                <Link className="button" to="/">
                  Back to projects
                </Link>
              </div>
            }
          />
        </Routes>
      </main>
    </BrowserRouter>
  )
}
