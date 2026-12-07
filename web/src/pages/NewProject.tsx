import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, ApiError, productFieldOf, projectFieldOf, type Product } from '../lib/api'

const newProductOption = '__new__'

export function NewProject() {
  const navigate = useNavigate()
  const [products, setProducts] = useState<Product[]>([])
  const [name, setName] = useState('')
  const [repoUrl, setRepoUrl] = useState('')
  const [branch, setBranch] = useState('main')
  const [product, setProduct] = useState('')
  const [productName, setProductName] = useState('')
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({})
  const [formError, setFormError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    let active = true
    api.products().then(
      (list) => active && setProducts(list),
      () => active && setProducts([]),
    )
    return () => {
      active = false
    }
  }, [])

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    setFieldErrors({})
    setFormError(null)
    setSubmitting(true)
    try {
      let productId = product
      if (product === newProductOption) {
        try {
          const created = await api.createProduct(productName)
          setProducts((list) => [...list, created])
          setProduct(created.id)
          setProductName('')
          productId = created.id
        } catch (e) {
          if (e instanceof ApiError && productFieldOf(e)) {
            setFieldErrors({ productName: e.message })
          } else {
            setFormError(e instanceof Error ? e.message : 'Failed to create the product')
          }
          return
        }
      }
      try {
        const created = await api.createProject({ name, repoUrl, branch, productId })
        navigate(`/projects/${created.id}`)
      } catch (e) {
        const field = e instanceof ApiError ? projectFieldOf(e) : null
        if (field) {
          setFieldErrors({ [field]: (e as ApiError).message })
        } else {
          setFormError(e instanceof Error ? e.message : 'Failed to create the project')
        }
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="page frame narrow">
      <div className="page-head">
        <div>
          <h1>New project</h1>
          <p className="lead">Point the server at a Git repository. It builds the branch on every new commit.</p>
        </div>
      </div>
      <form className="panel form" onSubmit={(e) => void submit(e)} noValidate>
        {formError && <div className="alert error">{formError}</div>}

        <label className="field">
          <span>Name</span>
          <input value={name} onChange={(e) => setName(e.target.value)} placeholder="core" autoFocus />
          {fieldErrors.name && <small className="field-error">{fieldErrors.name}</small>}
        </label>

        <label className="field">
          <span>Git URL</span>
          <input
            value={repoUrl}
            onChange={(e) => setRepoUrl(e.target.value)}
            placeholder="https://github.com/user/repo.git"
          />
          {fieldErrors.repoUrl && <small className="field-error">{fieldErrors.repoUrl}</small>}
        </label>

        <label className="field">
          <span>Branch</span>
          <input value={branch} onChange={(e) => setBranch(e.target.value)} />
          {fieldErrors.branch && <small className="field-error">{fieldErrors.branch}</small>}
        </label>

        <label className="field">
          <span>Product</span>
          <select value={product} onChange={(e) => setProduct(e.target.value)}>
            <option value="">No product</option>
            {products.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
            <option value={newProductOption}>New product...</option>
          </select>
        </label>

        {product === newProductOption && (
          <label className="field">
            <span>New product name</span>
            <input value={productName} onChange={(e) => setProductName(e.target.value)} />
            {fieldErrors.productName && <small className="field-error">{fieldErrors.productName}</small>}
          </label>
        )}

        <div className="form-actions">
          <Link className="button" to="/">
            Cancel
          </Link>
          <button type="submit" className="button primary" disabled={submitting}>
            {submitting ? 'Creating...' : 'Create project'}
          </button>
        </div>
      </form>
    </div>
  )
}
